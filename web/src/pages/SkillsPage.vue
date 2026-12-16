<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { Check, ChevronRight, CircleAlert, Download, PenLine, Pin, RefreshCw, Search, TriangleAlert, Inbox } from "@lucide/vue";
import Button from "@/components/ui/Button.vue";
import Input from "@/components/ui/Input.vue";
import Table from "@/components/ui/Table.vue";
import Badge from "@/components/ui/Badge.vue";
import Modal from "@/components/ui/Modal.vue";
import Drawer from "@/components/ui/Drawer.vue";
import Alert from "@/components/ui/Alert.vue";
import CodeBlock from "@/components/ui/CodeBlock.vue";
import Skeleton from "@/components/ui/Skeleton.vue";
import Checkbox from "@/components/ui/Checkbox.vue";
import {
  agentShort, ask, busy, cachedDoc, checkUpdates, checking, exec, reaches, repoOf, run, short, shortSource, showLog, skillDoc, state, toast, when,
  type Choice, type Finding, type Outcome, type Skill,
} from "@/lss";

const filter = ref("");
const installing = ref(false);
const src = ref("");
const offered = ref<Choice[]>([]); // skills found in a multi-skill source
const picked = ref<Record<string, boolean>>({});
const selected = ref<string | null>(null);
const doc = ref<{ content: string; findings: Finding[] | null } | null>(null);
const docError = ref("");

const skills = computed(() => state.value?.skills ?? []);
const agents = computed(() => (state.value?.targets ?? []).filter((t) => t.enabled));
const waiting = computed(() => skills.value.filter((s) => s.update_to));
const groups = computed(() => {
  const q = filter.value.trim().toLowerCase();
  const rows = skills.value.filter((s) => !q || s.name.includes(q) || (s.description ?? "").toLowerCase().includes(q));
  const m = new Map<string, Skill[]>();
  rows.forEach((s) => m.set(repoOf(s), [...(m.get(repoOf(s)) ?? []), s]));
  return [...m];
});
// A source with several skills folds into one row; the choice per source is
// remembered, and a filter always shows its matches.
const FOLD_KEY = "lss-skill-groups";
const folds = ref<Record<string, boolean>>(JSON.parse(localStorage.getItem(FOLD_KEY) || "{}"));
const foldable = (items: Skill[]) => items.length > 1;
const isOpen = (repo: string, items: Skill[]) => !foldable(items) || !!filter.value.trim() || (folds.value[repo] ?? false);
function toggle(repo: string, items: Skill[]) {
  folds.value = { ...folds.value, [repo]: !isOpen(repo, items) };
  localStorage.setItem(FOLD_KEY, JSON.stringify(folds.value));
}
const allOpen = computed(() => groups.value.filter(([, i]) => foldable(i)).every(([r, i]) => isOpen(r, i)));
function toggleAll() {
  const open = !allOpen.value;
  folds.value = Object.fromEntries(groups.value.filter(([, i]) => foldable(i)).map(([r]) => [r, open]));
  localStorage.setItem(FOLD_KEY, JSON.stringify(folds.value));
}
// what a folded row shows: per agent all / some / none, and the badges summed
function reachOf(items: Skill[], t: Parameters<typeof reaches>[1]) {
  const n = items.filter((s) => reaches(s, t)).length;
  return n === items.length ? "true" : n ? "some" : "false";
}
const sum = (items: Skill[]) => ({
  updates: items.filter((s) => s.update_to).length,
  high: items.reduce((a, s) => a + (s.high || 0), 0),
  medium: items.reduce((a, s) => a + (s.medium || 0), 0),
  excluded: items.filter((s) => s.excluded).length,
});

const current = computed(() => skills.value.find((s) => s.name === selected.value));
const checkedText = computed(() => {
  if (checking.value) return "正在 GitHub 檢查新版本…";
  const at = state.value?.updates_checked;
  const n = waiting.value.length;
  if (!at) return "還沒檢查過新版本。";
  return (n ? `${n} 個 skill 有新版` : "全部都是最新版") + `，${when(at)} 檢查過。`;
});

const chosen = computed(() => offered.value.filter((c) => picked.value[c.name]).map((c) => c.name));

// The install dialog stays open through the whole install: it shows the
// work while it runs and what arrived where when it is done, so nothing
// happens out of sight. Closing it early lets the install finish in the
// background, with a toast at the end.
type Phase = "form" | "working" | "done" | "failed";
const phase = ref<Phase>("form");
const outcome = ref<Outcome | null>(null);
const working = ref(""); // the source being installed, shortened
const fromNet = ref(true);
const elapsed = ref(0);
let ticker: number | undefined;
const fresh = ref<string[]>([]); // just installed: highlighted in the table
const installed = computed(() => outcome.value?.report?.installed ?? []);
const landed = computed(() => {
  const r = outcome.value?.report;
  if (!r?.deployed) return [];
  return r.deployed.flatMap((d) => d.agents.map((a) => ({
    name: state.value?.targets.find((t) => t.name === a)?.label ?? a,
    ok: !d.error && installed.value.some((n) => d.skills.includes(n) && !d.skipped?.some((x) => x.skill === n)),
  })));
});

function openInstall() {
  installing.value = true;
  nextTick(() => document.getElementById("install-src")?.focus());
}
watch(src, () => (offered.value = []));
async function install(all = false) {
  const s = src.value.trim();
  if (!s) return;
  const args = ["install", s];
  if (all) args.push("--all");
  else if (chosen.value.length) args.push("--skill", chosen.value.join(","));
  working.value = shortSource(s) + (chosen.value.length ? `（${chosen.value.length} 個）` : "");
  fromNet.value = !/^(file:|\/|~|\.|[A-Za-z]:[\\/])/.test(s);
  phase.value = "working";
  elapsed.value = 0;
  ticker = window.setInterval(() => elapsed.value++, 1000);
  const o = await exec(args, "安裝 " + working.value);
  clearInterval(ticker);
  if (!o) return void (phase.value = "form");
  outcome.value = o;
  if (o.choices) {
    // the source holds several skills: ask which
    offered.value = o.choices;
    picked.value = {};
    phase.value = "form";
    installing.value = true;
    return;
  }
  if (!o.ok) {
    phase.value = "failed"; // what was typed stays, to be corrected
    if (!installing.value) toast("沒有安裝完成：" + working.value, "warning", "按左下角的訊息紀錄看原因。");
    return;
  }
  phase.value = "done";
  src.value = "";
  offered.value = [];
  picked.value = {};
  fresh.value = o.report?.installed ?? [];
  if (!installing.value) {
    // closed early: say it here, and point at the rows
    toast(`已安裝 ${fresh.value.join("、") || working.value}`, o.notes.warn.length ? "warning" : "success", [o.notes.ok, ...o.notes.warn].filter(Boolean).join("；") || undefined);
    showFresh();
  }
}
// the next install starts from an empty form
function again() {
  phase.value = "form";
  outcome.value = null;
  nextTick(() => document.getElementById("install-src")?.focus());
}
function finish(open?: string) {
  installing.value = false;
  if (open) select(open);
}
// when the dialog closes after an install, unfold and mark the new rows
watch(installing, (on) => {
  if (on) return;
  if (phase.value === "done") {
    showFresh();
    phase.value = "form";
  } else if (phase.value === "failed") phase.value = "form";
});
function showFresh() {
  const names = fresh.value;
  if (!names.length) return;
  filter.value = "";
  for (const [repo, items] of groups.value) if (items.some((s) => names.includes(s.name)) && !isOpen(repo, items)) toggle(repo, items);
  nextTick(() => document.querySelector(`[data-skill="${names[0]}"]`)?.scrollIntoView({ block: "center", behavior: matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth" }));
  window.setTimeout(() => (fresh.value = []), 4000);
}

async function newSkill() {
  const name = await ask("新 skill 的名稱", "只能用小寫英文、數字和 -，例如 meeting-notes。會建立在 hub 裡，再用你習慣的編輯器修改 SKILL.md。", "建立", "");
  if (name) run(["new", name], "建立 " + name, "已建立 " + name);
}
async function adopt() {
  const ok = await ask(
    "收進電腦裡現有的 skills？",
    "會把各 agent 資料夾裡不是 lss 管的 skill 搬進 hub，原本的移到 ~/.lss/backups。如果那些 skill 是 skillshare 等其他工具在管，請先不要這樣做，兩邊會互搶。",
    "收進來",
  );
  if (ok !== null) run(["import"], "收進電腦裡現有的 skills", "已收進電腦裡現有的 skills");
}
async function remove(name: string) {
  const ok = await ask(`移除 ${name}？`, "每台連到同一個 GitHub repo 的電腦都會一起移除。", "移除");
  if (ok !== null) {
    selected.value = null;
    run(["remove", name], "移除 " + name, "已移除 " + name);
  }
}
function select(name: string) {
  selected.value = name;
  const g = groups.value.find(([, items]) => items.some((s) => s.name === name));
  if (g && !isOpen(g[0], g[1])) toggle(g[0], g[1]);
}

watch(selected, async (name) => {
  docError.value = "";
  doc.value = name ? cachedDoc(name) ?? null : null;
  if (!name) return;
  try {
    const r = await skillDoc(name);
    if (selected.value === name) doc.value = r;
  } catch (e) {
    if (!doc.value) docError.value = (e as Error).message;
  }
});
// refresh SKILL.md after a command changed the selected skill
watch(() => current.value?.commit, () => selected.value && skillDoc(selected.value).then((r) => (doc.value = r)).catch(() => {}));

function onKey(e: KeyboardEvent) {
  const typing = /INPUT|SELECT|TEXTAREA/.test((document.activeElement as HTMLElement | null)?.tagName ?? "");
  if (e.key === "/" && !typing && !document.querySelector("dialog[open]")) {
    e.preventDefault();
    nextTick(() => document.getElementById("filter")?.focus());
  }
  if (e.key === "Escape" && (document.activeElement as HTMLElement | null)?.id === "filter") filter.value = "";
}
onMounted(() => addEventListener("keydown", onKey));
onBeforeUnmount(() => removeEventListener("keydown", onKey));

defineExpose({ openInstall, newSkill, select });
</script>

<template>
  <section aria-labelledby="skills-title">
    <header class="page-head">
      <div>
        <h1 id="skills-title" class="page-title">Skills<span class="count">{{ skills.length }}</span></h1>
        <p class="page-lede" aria-live="polite">{{ checkedText }}</p>
      </div>
      <div class="flex w-full flex-wrap items-end gap-2 sm:w-auto">
        <span class="label-sr w-full sm:w-56"><Input id="filter" v-model="filter" label="篩選名稱或說明" placeholder="篩選…（按 /）" size="sm" /></span>
        <Button v-if="waiting.length" variant="outline" size="sm" :prefix-icon="RefreshCw" :disabled="!!busy"
          @click="run(['update'], '全部更新', '已全部更新到最新版本')">更新 {{ waiting.length }} 個新版</Button>
        <Button v-else variant="outline" color="neutral" size="sm" :prefix-icon="Search" :loading="checking" @click="checkUpdates(true)">檢查更新</Button>
        <Button v-if="groups.some(([, i]) => foldable(i)) && !filter.trim()" variant="soft" color="neutral" size="sm" @click="toggleAll">{{ allOpen ? "全部收合" : "全部展開" }}</Button>
        <Button size="sm" :prefix-icon="Download" :loading="phase === 'working'" @click="openInstall">{{ phase === "working" ? "安裝中…" : "安裝 skill" }}</Button>
      </div>
    </header>

    <Table caption="Skills 與這台電腦的 agents：實心點代表已放進那個 agent" class="reach-table" variant="surface"
      :column-count="agents.length + 2" :empty="!groups.length"
      :empty-text="skills.length ? `沒有符合「${filter}」的 skill，換個關鍵字，或按 Esc 清除篩選。` : '還沒有任何 skill。按「安裝 skill」，貼上 anthropics/skills/skills/pdf 試試看。'">
      <template #header>
        <thead>
          <tr>
            <th scope="col">Skill</th>
            <th v-for="t in agents" :key="t.name" scope="col" class="agent" :title="t.label">{{ agentShort(t) }}</th>
            <th scope="col" class="status w-40">狀態</th>
          </tr>
        </thead>
      </template>
      <tbody v-for="[repo, items] in groups" :key="repo">
        <tr v-if="!foldable(items) || isOpen(repo, items)" class="reach-group">
          <th scope="rowgroup" :colspan="agents.length + 2">
            <button v-if="foldable(items)" type="button" class="group-toggle" :aria-expanded="true" :disabled="!!filter.trim()" @click="toggle(repo, items)">
              <ChevronRight class="group-chevron" aria-hidden="true" />{{ repo }}<span class="quiet">{{ items.length }} 個</span><span class="group-hint">收合</span>
            </button>
            <template v-else>{{ repo }}<span class="quiet">{{ items.length }}</span></template>
          </th>
        </tr>
        <tr v-else class="reach-group reach-folded" data-row @click="toggle(repo, items)">
          <th scope="rowgroup">
            <button type="button" class="group-toggle" :aria-expanded="false" @click.stop="toggle(repo, items)">
              <ChevronRight class="group-chevron" aria-hidden="true" />{{ repo }}<span class="quiet">{{ items.length }} 個</span><span class="group-hint">展開</span>
            </button>
            <span class="skill-desc group-names">{{ items.map((s) => s.name).join("、") }}</span>
            <span class="status-inline mt-2 flex-wrap gap-1">
              <Badge v-if="sum(items).updates" color="primary" size="sm">{{ sum(items).updates }} 個有新版</Badge>
              <Badge v-if="sum(items).high" color="destructive" variant="soft" size="sm">{{ sum(items).high }} 項高風險</Badge>
              <Badge v-else-if="sum(items).medium" color="warning" variant="soft" size="sm">{{ sum(items).medium }} 項要留意</Badge>
            </span>
          </th>
          <td v-for="t in agents" :key="t.name" class="agent">
            <span class="reach" :data-on="reachOf(items, t)" :title="{ true: '全部放進 ', some: '部分放進 ', false: '都沒有放進 ' }[reachOf(items, t)] + t.label" />
            <span class="sr-only">{{ { true: "全部放進", some: "部分放進", false: "都沒有放進" }[reachOf(items, t)] }} {{ t.label }}</span>
          </td>
          <td class="status">
            <span class="flex flex-wrap gap-1">
              <Badge v-if="sum(items).updates" color="primary" size="sm">{{ sum(items).updates }} 個有新版</Badge>
              <Badge v-if="sum(items).high" color="destructive" variant="soft" size="sm">{{ sum(items).high }} 項高風險</Badge>
              <Badge v-else-if="sum(items).medium" color="warning" variant="soft" size="sm">{{ sum(items).medium }} 項要留意</Badge>
              <Badge v-if="sum(items).excluded" color="secondary" variant="outline" size="sm">{{ sum(items).excluded }} 個這台不用</Badge>
            </span>
          </td>
        </tr>
        <tr v-for="s in isOpen(repo, items) ? items : []" :key="s.name" data-row :data-skill="s.name" :data-fresh="fresh.includes(s.name) || undefined" :aria-selected="selected === s.name" @click="select(s.name)">
          <th scope="row" class="font-normal">
            <span class="skill-line"><button type="button" class="skill-name" :aria-expanded="selected === s.name" @click.stop="select(s.name)">{{ s.name }}</button><span v-if="fresh.includes(s.name)" class="fresh-tag">剛裝好</span></span>
            <span class="skill-desc">{{ s.description || "沒有說明" }}</span>
            <span class="status-inline mt-2 flex-wrap gap-1">
              <Badge v-if="s.update_to" color="primary" size="sm">有新版</Badge>
              <Badge v-if="s.high" color="destructive" variant="soft" size="sm">{{ s.high }} 項高風險</Badge>
              <Badge v-else-if="s.medium" color="warning" variant="soft" size="sm">{{ s.medium }} 項要留意</Badge>
              <Badge v-if="s.pinned" color="secondary" variant="outline" size="sm">固定版本</Badge>
              <Badge v-if="s.excluded" color="secondary" variant="outline" size="sm">這台不用</Badge>
            </span>
            <span v-if="agents.length" class="reach-sum">放進 {{ agents.filter((t) => reaches(s, t)).length }}/{{ agents.length }} 個 agent</span>
          </th>
          <td v-for="t in agents" :key="t.name" class="agent">
            <span class="reach" :data-on="reaches(s, t)" :title="(reaches(s, t) ? '已放進 ' : '沒有放進 ') + t.label" />
            <span class="sr-only">{{ reaches(s, t) ? "已放進" : "沒有放進" }} {{ t.label }}</span>
          </td>
          <td class="status">
            <span class="flex flex-wrap gap-1">
              <Badge v-if="s.update_to" color="primary" size="sm">有新版</Badge>
              <Badge v-if="s.high" color="destructive" variant="soft" size="sm">{{ s.high }} 項高風險</Badge>
              <Badge v-else-if="s.medium" color="warning" variant="soft" size="sm">{{ s.medium }} 項要留意</Badge>
              <Badge v-if="s.pinned" color="secondary" variant="outline" size="sm">固定版本</Badge>
              <Badge v-if="s.excluded" color="secondary" variant="outline" size="sm">這台不用</Badge>
            </span>
          </td>
        </tr>
      </tbody>
    </Table>
    <p v-if="!agents.length && skills.length" class="quiet mt-3 text-sm">這台電腦還沒開啟任何 agent，skills 只存在 hub。到 Agents 頁打開要用的工具。</p>

    <div class="mt-8 flex flex-wrap items-center gap-2">
      <span class="quiet mr-2 text-sm">也可以</span>
      <Button variant="soft" color="neutral" size="sm" :prefix-icon="PenLine" :disabled="!!busy" @click="newSkill">寫一個新的 skill</Button>
      <Button variant="soft" color="neutral" size="sm" :prefix-icon="Inbox" :disabled="!!busy" @click="adopt">收進電腦裡現有的 skills</Button>
      <Button variant="soft" color="neutral" size="sm" :prefix-icon="Search" :loading="checking" @click="checkUpdates(true)">再檢查一次新版</Button>
    </div>
  </section>

  <Modal id="install" v-model="installing" variant="surface" :close-label="phase === 'working' ? '在背景繼續' : '關閉'"
    :title="{ form: '安裝 skill', working: '正在安裝', done: '安裝好了', failed: '沒有安裝完成' }[phase]"
    :description="phase === 'form' ? '貼 GitHub 網址、owner/repo/資料夾 或電腦裡的資料夾。每次安裝前都會先做安全掃描。' : undefined">
    <form v-if="phase === 'form'" id="install-form" class="grid gap-4" novalidate @submit.prevent="install()">
      <Input id="install-src" v-model="src" label="從哪裡安裝" placeholder="anthropics/skills/skills/pdf" required
        hint="repo 裡有很多個 skill 時，會先列出來讓你勾選。" />
      <fieldset v-if="offered.length" class="grid gap-3">
        <legend class="mb-2 text-sm">這裡有 {{ offered.length }} 個 skill，勾選要安裝的（已選 {{ chosen.length }} 個）</legend>
        <div class="grid max-h-80 gap-3 overflow-y-auto pr-2">
          <Checkbox v-for="c in offered" :id="`pick-${c.name}`" :key="c.name" v-model="picked[c.name]" :label="c.name" :hint="c.description" />
        </div>
      </fieldset>
    </form>

    <div v-else-if="phase === 'working'" class="install-work" role="status" aria-live="polite">
      <p class="install-src mono">{{ working }}</p>
      <ol class="install-steps" aria-label="安裝會經過的步驟">
        <li>下載</li><li>安全掃描</li><li>存進 hub</li><li>放進 agents</li>
      </ol>
      <div class="install-track" aria-hidden="true"><span /></div>
      <p class="quiet text-sm">已經 {{ elapsed }} 秒。{{ fromNet ? "從 GitHub 下載要看網路速度；" : "" }}可以先關掉這個視窗，裝好會通知你。</p>
    </div>

    <div v-else-if="phase === 'done'" class="install-done" role="status" aria-live="polite">
      <span class="install-mark" aria-hidden="true"><Check /></span>
      <div class="grid gap-1">
        <p class="install-names">{{ installed.join("、") || working }}</p>
        <p class="quiet text-sm">已存進 hub。{{ state?.ahead || state?.dirty ? "推送之後，其他電腦拉取就會拿到。" : "" }}</p>
      </div>
      <ul v-if="landed.length" class="install-landed" aria-label="放進了哪些 agent">
        <li v-for="a in landed" :key="a.name" :data-ok="a.ok"><span class="reach" :data-on="a.ok" aria-hidden="true" />{{ a.name }}<span class="sr-only">{{ a.ok ? "：已放進" : "：沒有放進" }}</span></li>
      </ul>
      <Alert v-for="(w, i) in outcome?.notes.warn ?? []" :id="`install-warn-${i}`" :key="i" size="sm" color="warning" variant="soft" :title="w" persistent />
    </div>

    <div v-else class="install-done" role="alert">
      <span class="install-mark" data-bad aria-hidden="true"><CircleAlert /></span>
      <div class="grid gap-1">
        <p class="install-names">{{ working }}</p>
        <p class="text-sm">{{ outcome?.errorZh }}</p>
        <p v-if="outcome?.error" class="quiet mono break-all text-xs">{{ outcome.error }}</p>
      </div>
    </div>

    <template #footer="{ close }">
      <template v-if="phase === 'form'">
        <Button variant="outline" color="neutral" @click="close">取消</Button>
        <Button v-if="offered.length" variant="outline" :disabled="!!busy" @click="install(true)">全部安裝</Button>
        <Button :disabled="!src.trim() || !!busy || (offered.length > 0 && !chosen.length)" @click="install()">
          {{ offered.length ? `安裝選取的 ${chosen.length} 個` : "安裝" }}</Button>
      </template>
      <Button v-else-if="phase === 'working'" variant="outline" color="neutral" @click="close">在背景繼續</Button>
      <template v-else-if="phase === 'done'">
        <Button variant="outline" color="neutral" :prefix-icon="Download" @click="again">再安裝一個</Button>
        <Button v-if="installed.length === 1" variant="outline" color="neutral" @click="finish(installed[0])">看看 {{ installed[0] }}</Button>
        <Button @click="finish()">完成</Button>
      </template>
      <template v-else>
        <Button variant="outline" color="neutral" @click="showLog">完整訊息</Button>
        <Button @click="again">修改後再試</Button>
      </template>
    </template>
  </Modal>

  <Drawer id="detail" :model-value="!!current" side="right" size="lg" variant="surface" close-label="關閉"
    :title="current?.name ?? ''" :description="current?.description || '沒有說明'" @update:model-value="(v) => !v && (selected = null)">
    <div v-if="current" class="grid gap-6">
      <div class="flex flex-wrap gap-2">
        <template v-if="current.source !== 'local'">
          <Button size="sm" :variant="current.update_to ? 'solid' : 'outline'" :prefix-icon="RefreshCw" :disabled="!!busy"
            @click="run(['update', current.name], '更新 ' + current.name, '已更新 ' + current.name)">{{ current.update_to ? "更新到新版" : "更新" }}</Button>
          <Button size="sm" variant="outline" color="neutral" :prefix-icon="Pin" :disabled="!!busy"
            @click="run([current.pinned ? 'unpin' : 'pin', current.name], current.pinned ? '取消固定' : '固定版本', current.pinned ? '已取消固定，之後會跟著更新' : '已固定在目前版本')">{{ current.pinned ? "取消固定" : "固定版本" }}</Button>
        </template>
        <Button size="sm" variant="outline" color="neutral" :disabled="!!busy"
          @click="run([current.excluded ? 'include' : 'exclude', current.name], current.excluded ? '在這台使用' : '這台不用', current.excluded ? '這台電腦會使用 ' + current.name : '這台電腦不再使用 ' + current.name)">{{ current.excluded ? "在這台使用" : "這台不用" }}</Button>
        <Button size="sm" variant="outline" color="destructive" :disabled="!!busy" @click="remove(current.name)">移除</Button>
      </div>

      <dl class="grid grid-cols-[6rem_1fr] gap-x-4 gap-y-2 text-sm">
        <dt class="text-balsa-muted-foreground">來源</dt>
        <dd class="break-all font-mono">{{ current.source === "local" ? "自己寫的" : repoOf(current) + (current.path ? "/" + current.path : "") }}{{ current.ref ? "@" + current.ref : "" }}</dd>
        <template v-if="current.commit"><dt class="text-balsa-muted-foreground">版本</dt><dd class="font-mono">{{ short(current.commit) }}<template v-if="current.update_to"> → 新版 {{ short(current.update_to) }}</template></dd></template>
        <template v-if="current.updated_at"><dt class="text-balsa-muted-foreground">更新於</dt><dd>{{ when(current.updated_at) }}</dd></template>
        <template v-if="current.targets?.length"><dt class="text-balsa-muted-foreground">只給</dt><dd>{{ current.targets.join("、") }}</dd></template>
      </dl>

      <div v-if="doc?.findings?.length" class="grid gap-2">
        <h3 class="font-balsa-title font-semibold">安全掃描</h3>
        <Alert v-for="(f, i) in doc.findings" :id="`finding-${i}`" :key="i" size="sm" :icon="TriangleAlert"
          :color="f.severity === 'high' ? 'destructive' : 'warning'" variant="soft"
          :title="(f.severity === 'high' ? '高風險：' : '要留意：') + f.text" :description="`${f.file} 第 ${f.line} 行（${f.rule}）`" persistent />
      </div>

      <div class="grid gap-2">
        <h3 class="font-balsa-title font-semibold">SKILL.md</h3>
        <CodeBlock v-if="doc" :code="doc.content" label="SKILL.md" language="markdown" wrap :collapsed-lines="40" />
        <Alert v-else-if="docError" id="doc-error" color="destructive" variant="soft" title="讀不到內容" :description="docError" persistent />
        <Skeleton v-else class="h-40" />
      </div>
    </div>
  </Drawer>
</template>
