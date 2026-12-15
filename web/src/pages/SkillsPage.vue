<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { Download, PenLine, Pin, RefreshCw, Search, TriangleAlert, Inbox } from "@lucide/vue";
import Button from "@/components/ui/Button.vue";
import Input from "@/components/ui/Input.vue";
import Table from "@/components/ui/Table.vue";
import Badge from "@/components/ui/Badge.vue";
import Modal from "@/components/ui/Modal.vue";
import Drawer from "@/components/ui/Drawer.vue";
import Alert from "@/components/ui/Alert.vue";
import CodeBlock from "@/components/ui/CodeBlock.vue";
import Skeleton from "@/components/ui/Skeleton.vue";
import Kbd from "@/components/ui/Kbd.vue";
import Checkbox from "@/components/ui/Checkbox.vue";
import {
  ask, busy, cachedDoc, checkUpdates, checking, repoOf, run, short, skillDoc, state, when,
  type Choice, type Finding, type Skill,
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
const waiting = computed(() => skills.value.filter((s) => s.update_to));
const groups = computed(() => {
  const q = filter.value.trim().toLowerCase();
  const rows = skills.value.filter((s) => !q || s.name.includes(q) || (s.description ?? "").toLowerCase().includes(q));
  const m = new Map<string, Skill[]>();
  rows.forEach((s) => m.set(repoOf(s), [...(m.get(repoOf(s)) ?? []), s]));
  return [...m];
});
const current = computed(() => skills.value.find((s) => s.name === selected.value));
const checkedText = computed(() => {
  if (checking.value) return "正在 GitHub 檢查新版本…";
  const at = state.value?.updates_checked;
  const n = waiting.value.length;
  if (!at) return "還沒檢查過新版本。";
  return (n ? `${n} 個 skill 有新版` : "全部都是最新版") + `，${when(at)} 檢查。`;
});

const chosen = computed(() => offered.value.filter((c) => picked.value[c.name]).map((c) => c.name));

function openInstall() {
  installing.value = true;
}
watch(src, () => (offered.value = []));
// install runs once; when the source holds several skills, lss answers with
// the list and the modal turns into a checklist.
async function install(all = false) {
  const s = src.value.trim();
  if (!s) return;
  const args = ["install", s];
  if (all) args.push("--all");
  else if (chosen.value.length) args.push("--skill", chosen.value.join(","));
  installing.value = false;
  const choices = await run(args, "安裝 " + s, chosen.value.length ? `已安裝 ${chosen.value.join("、")}` : "已安裝");
  if (choices) {
    offered.value = choices;
    picked.value = {};
    installing.value = true;
    return;
  }
  offered.value = [];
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
  <section aria-labelledby="skills-title" class="grid gap-6">
    <header class="flex flex-wrap items-end gap-4">
      <div class="mr-auto">
        <h1 id="skills-title" class="font-balsa-title text-3xl font-semibold">Skills <span class="text-balsa-muted-foreground">{{ skills.length }}</span></h1>
        <p class="mt-1 text-sm text-balsa-muted-foreground" aria-live="polite">{{ checkedText }}</p>
      </div>
      <div class="flex w-full items-end gap-2 sm:w-auto">
        <Input id="filter" v-model="filter" label="篩選名稱或說明" placeholder="篩選…" size="sm" class="w-full sm:w-56" />
        <Kbd :keys="['/']" size="sm" accessible-label="按斜線鍵篩選" class="mb-2 hidden sm:inline-flex" />
      </div>
      <Button :prefix-icon="Download" @click="openInstall">安裝 skill</Button>
    </header>

    <Alert v-if="waiting.length" id="updates" color="info" variant="soft" :icon="RefreshCw"
      :title="`${waiting.length} 個 skill 在 GitHub 上有新版`" :description="waiting.map((s) => s.name).join('、')">
      <template #actions>
        <Button size="sm" :disabled="!!busy" @click="run(['update'], '全部更新', '已全部更新到最新版本')">全部更新</Button>
      </template>
    </Alert>

    <Table caption="Skills，依來源分組" variant="surface" density="compact" :column-count="3" :empty="!groups.length"
      :empty-text="skills.length ? `沒有符合「${filter}」的 skill，換個關鍵字，或按 Esc 清除篩選。` : '還沒有任何 skill。按「安裝 skill」，貼上 anthropics/skills/skills/pdf 試試看。'">
      <template #header>
        <thead><tr><th scope="col">名稱</th><th scope="col" class="hidden md:table-cell">說明</th><th scope="col">狀態</th></tr></thead>
      </template>
      <tbody v-for="[repo, items] in groups" :key="repo">
        <tr><th scope="rowgroup" colspan="3" class="pt-5 text-xs font-medium text-balsa-muted-foreground">{{ repo }} · {{ items.length }}</th></tr>
        <tr v-for="s in items" :key="s.name" :aria-selected="selected === s.name">
          <th scope="row" class="font-medium">
            <Button variant="soft" color="neutral" size="sm" :aria-expanded="selected === s.name" @click="select(s.name)">{{ s.name }}</Button>
          </th>
          <td class="hidden max-w-xl truncate text-balsa-muted-foreground md:table-cell">{{ s.description || "沒有說明" }}</td>
          <td>
            <span class="flex flex-wrap gap-1">
              <Badge v-if="s.update_to" color="info" size="sm">有新版</Badge>
              <Badge v-if="s.high" color="destructive" size="sm">{{ s.high }} 項高風險</Badge>
              <Badge v-else-if="s.medium" color="warning" variant="soft" size="sm">{{ s.medium }} 項要留意</Badge>
              <Badge v-if="s.pinned" color="secondary" variant="outline" size="sm">固定</Badge>
              <Badge v-if="s.excluded" color="secondary" variant="outline" size="sm">這台不用</Badge>
            </span>
          </td>
        </tr>
      </tbody>
    </Table>

    <div class="flex flex-wrap gap-2">
      <Button variant="outline" color="neutral" size="sm" :prefix-icon="Search" :loading="checking" @click="checkUpdates(true)">檢查更新</Button>
      <Button variant="outline" color="neutral" size="sm" :prefix-icon="RefreshCw" :disabled="!!busy" @click="run(['update'], '全部更新', '已全部更新到最新版本')">全部更新</Button>
      <Button variant="outline" color="neutral" size="sm" :prefix-icon="PenLine" :disabled="!!busy" @click="newSkill">寫一個新的 skill</Button>
      <Button variant="outline" color="neutral" size="sm" :prefix-icon="Inbox" :disabled="!!busy" @click="adopt">收進電腦裡現有的 skills</Button>
    </div>
  </section>

  <Modal id="install" v-model="installing" title="安裝 skill" variant="surface" close-label="取消"
    description="貼 GitHub 網址、owner/repo/資料夾 或電腦裡的資料夾。每次安裝前都會先做安全掃描。">
    <form id="install-form" class="grid gap-4" novalidate @submit.prevent="install()">
      <Input id="install-src" v-model="src" label="從哪裡安裝" placeholder="anthropics/skills/skills/pdf" required
        hint="repo 裡有很多個 skill 時，會先列出來讓你勾選。" />
      <fieldset v-if="offered.length" class="grid gap-3">
        <legend class="mb-2 text-sm">這裡有 {{ offered.length }} 個 skill，勾選要安裝的（已選 {{ chosen.length }} 個）</legend>
        <div class="grid max-h-80 gap-3 overflow-y-auto pr-2">
          <Checkbox v-for="c in offered" :id="`pick-${c.name}`" :key="c.name" v-model="picked[c.name]" :label="c.name" :hint="c.description" />
        </div>
      </fieldset>
    </form>
    <template #footer="{ close }">
      <Button variant="outline" color="neutral" @click="close">取消</Button>
      <Button v-if="offered.length" variant="outline" :disabled="!!busy" @click="install(true)">全部安裝</Button>
      <Button :disabled="!src.trim() || !!busy || (offered.length > 0 && !chosen.length)" @click="install()">
        {{ offered.length ? `安裝選取的 ${chosen.length} 個` : "安裝" }}</Button>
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
