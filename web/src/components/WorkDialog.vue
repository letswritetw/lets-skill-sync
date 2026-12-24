<script setup lang="ts">
// One dialog for installs, updates and removals: the steps lss reports while
// it works, then what changed, where it arrived, and the push that shares it.
import { computed, ref, watch } from "vue";
import { Check, CircleAlert, Download, LoaderCircle, ShieldAlert, Upload, X } from "@lucide/vue";
import Modal from "@/components/ui/Modal.vue";
import Button from "@/components/ui/Button.vue";
import Alert from "@/components/ui/Alert.vue";
import { STEPS, VERBS, installAnyway, pushNow, showLog, state, work } from "@/lss";

const emit = defineEmits<{ open: [name: string] }>();

const verb = computed(() => VERBS[work.kind]);
// the word for taking a held-back skill in after all
const anyway = computed(() => (work.kind === "reattach" ? "接回" : work.kind === "update" ? "更新" : "安裝"));
const title = computed(() => {
  if (work.phase === "working") return `正在${verb.value}`;
  if (work.phase === "failed") return work.kind === "reattach" ? "沒有接回來源" : `沒有${verb.value}完成`;
  if (work.phase === "partial")
    return work.kind === "reattach"
      ? `接回 ${names.value.length} 個，${failed.value.length} 個沒有接回`
      : work.kind === "import"
        ? `收進 ${names.value.length} 個，${failed.value.length} 個沒有收進`
        : work.kind === "update"
          ? `更新 ${names.value.length} 個，${failed.value.length} 個沒有更新`
          : `裝好 ${names.value.length} 個，${failed.value.length} 個沒有裝`;
  if (work.kind === "update" && !names.value.length) return "已經是最新版";
  return { install: "安裝好了", update: "更新好了", remove: "移除了", reattach: "來源接回來了", import: "收進 hub 了" }[work.kind];
});
const steps = computed(() =>
  work.zip ? STEPS[work.kind].map((s) => (s.step === "fetch" ? { ...s, label: "解開 zip" } : s)) : STEPS[work.kind],
);
const at = computed(() => Math.max(0, steps.value.findIndex((s) => s.step === work.step)));
// done, now, todo or failed for each step
function stateOf(i: number) {
  if (work.phase === "done" || work.phase === "partial") return "done";
  if (i < at.value) return "done";
  if (i === at.value) return work.phase === "failed" ? "failed" : "now";
  return "todo";
}
const report = computed(() => work.outcome?.report);
const names = computed(() => report.value?.installed ?? report.value?.updated ?? report.value?.reattached ?? report.value?.removed ?? []);
// skills the audit held back: their lines can be read, then installed anyway
const risky = computed(() => failed.value.filter((f) => f.risky?.length));
const confirming = ref(false);
watch(() => work.outcome, () => (confirming.value = false));
const failed = computed(() => report.value?.failed ?? []);
const finished = computed(() => work.phase === "done" || work.phase === "partial");
const label = (n: string) => state.value?.targets.find((t) => t.name === n)?.label ?? n;
const landed = computed(() =>
  (report.value?.deployed ?? []).flatMap((d) =>
    d.agents.map((a) => ({
      name: label(a),
      ok: !d.error && (work.kind === "remove" || names.value.some((n) => d.skills.includes(n) && !d.skipped?.some((x) => x.skill === n))),
    })),
  ),
);
const canPush = computed(() => !!state.value?.remote && !!(state.value.ahead || state.value.dirty));
const shared = computed(() => (work.kind === "remove" ? "其他電腦拉取之後也會移除。" : "其他電腦拉取之後就會拿到。"));

function close() {
  work.open = false;
}
function again() {
  const go = work.again;
  work.open = false;
  go?.();
}
function look(name: string) {
  work.open = false;
  emit("open", name);
}
</script>

<template>
  <Modal id="work" v-model="work.open" variant="surface" :title="title" :close-label="work.phase === 'working' ? '在背景繼續' : '關閉'">
    <div class="work" :aria-busy="work.phase === 'working'">
      <p class="work-subject">
        <span v-if="work.phase === 'done'" class="work-mark" aria-hidden="true"><Check /></span>
        <span v-else-if="work.phase === 'partial'" class="work-mark" data-warn aria-hidden="true"><Check /></span>
        <span v-else-if="work.phase === 'failed'" class="work-mark" data-bad aria-hidden="true"><CircleAlert /></span>
        <span class="work-names">{{ finished && names.length ? names.join("、") : work.subject }}</span>
      </p>

      <ol class="work-steps" :aria-label="`${verb}的步驟`">
        <li v-for="(s, i) in steps" :key="s.step" :data-state="stateOf(i)">
          <span class="work-dot" aria-hidden="true">
            <Check v-if="stateOf(i) === 'done'" /><X v-else-if="stateOf(i) === 'failed'" /><LoaderCircle v-else-if="stateOf(i) === 'now'" class="work-spin" />
          </span>
          <span>{{ s.label }}</span>
          <span class="sr-only">{{ { done: "：完成", now: "：進行中", todo: "：還沒開始", failed: "：在這一步失敗" }[stateOf(i)] }}</span>
        </li>
      </ol>

      <p v-if="work.phase === 'working'" class="quiet text-sm" role="status" aria-live="polite">
        已經 {{ work.elapsed }} 秒。{{ work.slow && work.step === "fetch" ? "從 GitHub 下載要看網路速度；" : "" }}可以先關掉這個視窗，好了會通知你。
      </p>

      <template v-else-if="finished">
        <div role="status" aria-live="polite" class="grid gap-3">
          <p v-if="work.kind === 'update' && !names.length" class="text-sm">沒有 skill 需要更新。</p>
          <ul v-if="landed.length && names.length" class="work-landed" :aria-label="work.kind === 'remove' ? '從哪些 agent 移除' : '放進了哪些 agent'">
            <li v-for="a in landed" :key="a.name" :data-ok="a.ok">
              <span class="reach" :data-on="work.kind === 'remove' ? false : a.ok" aria-hidden="true" />{{ a.name }}
              <span class="sr-only">{{ work.kind === "remove" ? (a.ok ? "：已移除" : "：沒有移除") : a.ok ? "：已放進" : "：沒有放進" }}</span>
            </li>
          </ul>
          <div v-if="failed.length" class="work-failed">
            <p class="work-failed-head">沒有{{ work.kind === "import" ? "收進" : work.kind === "update" ? "更新" : "裝" }}的 {{ failed.length }} 個</p>
            <ul>
              <li v-for="f in failed" :key="f.skill">
                <b>{{ f.skill }}</b><span>{{ f.zh || f.why }}</span>
                <details v-if="f.risky?.length" class="work-risky">
                  <summary>看掃描到的 {{ f.risky.length }} 行</summary>
                  <ol>
                    <li v-for="(l, i) in f.risky" :key="i"><code>{{ l.file }}:{{ l.line }}</code><span>{{ l.text }}</span></li>
                  </ol>
                </details>
              </li>
            </ul>
          </div>
          <div v-if="risky.length" class="work-anyway">
          <template v-if="!confirming">
            <span>確定可以信任的話，可以略過安全掃描{{ anyway }}。</span>
            <Button size="sm" variant="outline" color="destructive" :prefix-icon="ShieldAlert" @click="confirming = true">仍要{{ anyway }} {{ risky.length }} 個</Button>
          </template>
          <template v-else>
            <span><b>再確認一次：</b>上面列出的指令，會在 agent 使用這些 skill 時照著執行。</span>
            <span class="flex gap-2">
              <Button size="sm" variant="outline" color="neutral" @click="confirming = false">先不要</Button>
              <Button size="sm" color="destructive" @click="installAnyway(risky.map((f) => f.skill))">我看過了，{{ anyway }}</Button>
            </span>
          </template>
        </div>
          <Alert v-for="(w, i) in work.outcome?.notes.warn ?? []" :id="`work-warn-${i}`" :key="i" size="sm" color="warning" variant="soft" :title="w" persistent />
        </div>
        <div v-if="names.length && (canPush || work.pushed)" class="work-push">
          <template v-if="work.pushed === 'ok'">
            <span class="work-mark small" aria-hidden="true"><Check /></span><span role="status">已推送到 GitHub。{{ shared }}</span>
          </template>
          <template v-else-if="work.pushed === 'failed'">
            <span role="alert">推送沒有成功。</span><Button size="sm" variant="outline" color="neutral" @click="showLog">看原因</Button>
          </template>
          <template v-else>
            <span>還沒推送：推送之後，{{ shared }}</span>
            <Button size="sm" :prefix-icon="Upload" :loading="work.pushing" @click="pushNow">現在推送</Button>
          </template>
        </div>
      </template>

      <div v-else role="alert" class="grid gap-3">
        <p v-if="failed.length !== 1" class="text-sm">{{ work.outcome?.errorZh }}</p>
        <div v-if="failed.length" class="work-failed">
            <ul>
            <li v-for="f in failed" :key="f.skill">
              <b>{{ f.skill }}</b><span>{{ f.zh || f.why }}</span>
              <details v-if="f.risky?.length" class="work-risky">
                <summary>看掃描到的 {{ f.risky.length }} 行</summary>
                <ol>
                  <li v-for="(l, i) in f.risky" :key="i"><code>{{ l.file }}:{{ l.line }}</code><span>{{ l.text }}</span></li>
                </ol>
              </details>
            </li>
          </ul>
        </div>
        <p v-if="work.outcome?.error && !failed.length" class="quiet mono break-all text-xs">{{ work.outcome.error }}</p>
        <div v-if="risky.length" class="work-anyway">
          <template v-if="!confirming">
            <span>確定可以信任的話，可以略過安全掃描{{ anyway }}。</span>
            <Button size="sm" variant="outline" color="destructive" :prefix-icon="ShieldAlert" @click="confirming = true">仍要{{ anyway }} {{ risky.length }} 個</Button>
          </template>
          <template v-else>
            <span><b>再確認一次：</b>上面列出的指令，會在 agent 使用這些 skill 時照著執行。</span>
            <span class="flex gap-2">
              <Button size="sm" variant="outline" color="neutral" @click="confirming = false">先不要</Button>
              <Button size="sm" color="destructive" @click="installAnyway(risky.map((f) => f.skill))">我看過了，{{ anyway }}</Button>
            </span>
          </template>
        </div>
      </div>
    </div>

    <template #footer>
      <Button v-if="work.phase === 'working'" variant="outline" color="neutral" @click="close">在背景繼續</Button>
      <template v-else-if="finished">
        <Button v-if="work.phase === 'partial'" variant="outline" color="neutral" @click="showLog">完整訊息</Button>
        <Button v-if="work.again && work.kind === 'install'" variant="outline" color="neutral" :prefix-icon="Download" @click="again">再安裝一個</Button>
        <Button v-if="work.kind !== 'remove' && names.length === 1" variant="outline" color="neutral" @click="look(names[0]!)">看看 {{ names[0] }}</Button>
        <Button @click="close">完成</Button>
      </template>
      <template v-else>
        <Button variant="outline" color="neutral" @click="showLog">完整訊息</Button>
        <Button v-if="work.again" @click="again">{{ work.kind === "reattach" ? "填上原本的位置再試" : "修改後再試" }}</Button>
        <Button v-else @click="close">關閉</Button>
      </template>
    </template>
  </Modal>
</template>
