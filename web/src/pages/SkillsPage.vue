<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { ChevronRight, Trash2, CircleQuestionMark, Download, FileArchive, FolderGit2, Link, Package, Upload, Link2, PenLine, Pin, RefreshCw, Search, TriangleAlert, Inbox } from "@lucide/vue";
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
  agentShort, ask, busy, cachedDoc, isZipSource, uploadZip, checkUpdates, checking, doWork, fresh, reaches, repoOf, run, short, shortSource, skillDoc, state, when, work,
  type Choice, type Finding, type Skill,
} from "@/lss";

const filter = ref("");
const installing = ref(false);
const src = ref("");
// a zip from this computer: picked or dropped, then sent to lss
const tab = ref<"url" | "zip">("url");
const zipFile = ref<File | null>(null);
const zipPath = ref(""); // where lss keeps the uploaded copy
const uploading = ref(false);
const uploadError = ref("");
const dragging = ref(false);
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
// Every source folds into one row, even with a single skill; the choice per
// source is remembered, and a filter always shows its matches.
const FOLD_KEY = "lss-skill-groups";
const folds = ref<Record<string, boolean>>(JSON.parse(localStorage.getItem(FOLD_KEY) || "{}"));
const foldable = (items: Skill[]) => items.length > 0;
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
// a group's heading: what kind of source, owner and name apart
function sourceOf(items: Skill[]) {
  const s = items[0]!;
  if (s.orphan) return { icon: CircleQuestionMark, owner: "", name: "來源不明", kind: "orphan" };
  if (s.source === "local") return { icon: PenLine, owner: "", name: "自己寫的", kind: "local" };
  if (isZipSource(s)) return { icon: FileArchive, owner: "", name: repoOf(s), kind: "zip" };
  const r = repoOf(s);
  const i = r.indexOf("/");
  return { icon: /github\.com/.test(s.source) ? Package : FolderGit2, owner: i > 0 ? r.slice(0, i + 1) : "", name: i > 0 ? r.slice(i + 1) : r, kind: "repo" };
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

// Submitting closes the form and the shared work dialog takes over: it
// shows the steps, the result, and offers another install from here.
const marked = ref<string[]>([]); // rows that just arrived or changed
const markLabel = ref("剛裝好");

function openInstall() {
  installing.value = true;
  nextTick(() => document.getElementById(tab.value === "zip" ? "install-zip" : "install-src")?.focus());
}
watch(src, () => (offered.value = []));
watch(zipFile, () => {
  zipPath.value = "";
  offered.value = [];
  uploadError.value = "";
});
function takeZip(f?: File | null) {
  if (!f) return;
  if (!/\.zip$/i.test(f.name)) {
    uploadError.value = `${f.name} 不是 zip 檔。`;
    return;
  }
  tab.value = "zip";
  zipFile.value = f;
}
function dropZip(e: DragEvent) {
  dragging.value = false;
  takeZip(e.dataTransfer?.files?.[0]);
}
const size = (n: number) => (n < 1 << 20 ? `${Math.max(1, Math.round(n / 1024))} KB` : `${(n / (1 << 20)).toFixed(1)} MB`);
// skills of unknown source: find where they came from
const lost = computed(() => skills.value.filter((s) => s.orphan));
// skills an agent folder already has its own copy of: lss leaves those alone
const blocked = computed(() => state.value?.blocked ?? []);
const blockedAgents = computed(() => [...new Set(blocked.value.flatMap((b) => b.agents))].map(agentLabel).join("、"));
const agentLabel = (n: string) => state.value?.targets.find((t) => t.name === n)?.label ?? n;
async function takeOver() {
  const names = blocked.value.map((b) => b.skill);
  const ok = await ask(
    `改用 hub 的 ${names.length} 個 skill？`,
    `${blockedAgents.value} 資料夾裡原本的 ${names.join("、")} 會先搬到 ~/.lss/backups，再換成 hub 裡的版本，之後跟其他 skill 一樣由 lss 同步。如果那些是 skillshare 等其他工具在管的，請改按「這台不用」。`,
    "改用 hub 的版本",
  );
  if (ok !== null) run(["sync", "--force"], "改用 hub 的版本", "已改用 hub 的版本，原本的備份在 ~/.lss/backups");
}
// which files differ, a few names each so the question stays readable
function diffText(d?: { changed?: string[]; only_a?: string[]; only_b?: string[] }) {
  if (!d) return "兩邊內容相同。";
  const part = (label: string, fs?: string[]) => {
    if (!fs?.length) return "";
    const shown = fs.slice(0, 5).join("、");
    return `${label} ${fs.length} 個：${shown}${fs.length > 5 ? " 等" : ""}。`;
  };
  return [part("內容不同的檔案", d.changed), part("只有你這份有的檔案", d.only_a), part("只有 hub 有的檔案", d.only_b)].filter(Boolean).join("");
}
async function replaceOne(b: { skill: string; agents: string[]; diff?: { changed?: string[]; only_a?: string[]; only_b?: string[] } }) {
  const ok = await ask(
    `${b.skill} 改用 hub 的版本？`,
    `${b.agents.map(agentLabel).join("、")} 資料夾裡的 ${b.skill} 和 hub 的版本不一樣。${diffText(b.diff)}按下去會把你那份移到 ~/.lss/backups，換成 hub 的版本；你那份的修改不會留在 hub，也不會推上 GitHub。要保留你的修改，請先備份或按「這台不用」。`,
    "移到備份並換成 hub 的版本",
  );
  if (ok !== null) run(["import", "--then-remove", b.skill], "換成 hub 的 " + b.skill, `已換成 hub 的 ${b.skill}，你原本那份在 ~/.lss/backups`);
}
function keepOwn() {
  const names = blocked.value.map((b) => b.skill);
  run(["exclude", ...names], "這台保留自己的版本", `這台不再放 ${names.join("、")}，agent 資料夾裡原本的照舊`);
}
// skills in the agents' folders that lss does not manage and has no copy of
const unmanaged = computed(() => state.value?.unmanaged ?? []);
const agentsOf = (u: { agents: string[] }) => u.agents.map(agentLabel).join("、");
async function adoptOne(name: string) {
  const ok = await ask(
    `收進 ${name}？`,
    "會複製到 hub，原本的移到 ~/.lss/backups，之後跟其他 skill 一樣由 lss 同步到各電腦。如果它是 skillshare 等其他工具在管的，兩邊會互搶，請先不要收。",
    "收進來",
  );
  if (ok !== null) run(["import", name], "收進 " + name, `已收進 ${name}，原本的備份在 ~/.lss/backups`);
}
// the whole list is long (dozens on a machine that used another tool), so it
// stays folded until asked for
const showUnmanaged = ref(false);
async function adoptAll() {
  const n = unmanaged.value.length;
  const ok = await ask(
    `把 ${n} 個 skill 全部收進 hub？`,
    `會複製到 hub，原本的移到 ~/.lss/backups，之後由 lss 同步到你所有的電腦。沒通過安全掃描的會自動略過並說明原因。如果它們是 skillshare 等其他工具在管的，兩邊會互搶，請先不要收。`,
    `全部收進來（${n} 個）`,
  );
  if (ok !== null) run(["import"], `收進 ${n} 個 skill`, `已收進 ${n} 個 skill，原本的備份在 ~/.lss/backups`);
}
async function dropOne(name: string) {
  const ok = await ask(
    `把 ${name} 從 agent 資料夾移走？`,
    "不會放進 hub，也不會推上 GitHub，只是把各 agent 資料夾裡的 " + name + " 移到 ~/.lss/backups。要找回來的話，從備份資料夾搬回去即可。",
    "移到備份",
  );
  if (ok !== null) run(["import", "--then-remove", name], "移走 " + name, `已把 ${name} 移到 ~/.lss/backups`);
}
const reattaching = ref(false);
const reSrc = ref("");
const reZip = ref<File | null>(null);
function openReattach() {
  selected.value = null;
  reSrc.value = "";
  reZip.value = null;
  reattaching.value = true;
}
async function reattach() {
  let s = reSrc.value.trim();
  let subject = s ? shortSource(s) : "你裝過的來源";
  if (reZip.value) {
    try {
      s = await uploadZip(reZip.value);
    } catch (e) {
      uploadError.value = (e as Error).message;
      return;
    }
    subject = reZip.value.name;
  }
  reattaching.value = false;
  doWork("reattach", s ? ["reattach", s] : ["reattach"], subject, { zip: !!reZip.value, slow: !reZip.value, again: openReattach });
}
const ready = computed(() => (tab.value === "zip" ? !!zipFile.value : !!src.value.trim()));

async function install(all = false) {
  let s = src.value.trim();
  let subject = shortSource(s);
  if (tab.value === "zip") {
    if (!zipFile.value) return;
    if (!zipPath.value) {
      uploading.value = true;
      try {
        zipPath.value = await uploadZip(zipFile.value);
      } catch (e) {
        uploadError.value = "zip 沒有傳到 lss：" + (e as Error).message;
        return;
      } finally {
        uploading.value = false;
      }
    }
    s = zipPath.value;
    subject = zipFile.value.name;
  }
  if (!s) return;
  const args = ["install", s];
  if (all) args.push("--all");
  else if (chosen.value.length) args.push("--skill", chosen.value.join(","));
  if (chosen.value.length) subject += `（${chosen.value.length} 個）`;
  installing.value = false;
  const zip = tab.value === "zip";
  const o = await doWork("install", args, subject, { slow: !zip && !/^(file:|\/|~|\.|[A-Za-z]:[\\/])/.test(s), zip, again: openInstall });
  if (o?.choices) {
    // the source holds several skills: ask which
    offered.value = o.choices;
    picked.value = {};
    installing.value = true;
    return;
  }
  if (o?.ok) {
    // the next install starts empty; a failure keeps what was chosen
    src.value = "";
    zipFile.value = null;
    offered.value = [];
    picked.value = {};
  }
}
function updateAll() {
  doWork("update", ["update"], `${waiting.value.length} 個有新版的 skill`);
}
function updateOne(name: string) {
  doWork("update", ["update", name], name);
}
// when the work dialog is gone, unfold and mark what changed
watch([() => work.open, fresh], () => {
  if (work.open || !fresh.value.length) return;
  const names = fresh.value;
  fresh.value = [];
  filter.value = "";
  for (const [repo, items] of groups.value) if (items.some((s) => names.includes(s.name)) && !isOpen(repo, items)) toggle(repo, items);
  markLabel.value = work.kind === "install" ? "剛裝好" : "剛更新";
  marked.value = names;
  nextTick(() => document.querySelector(`[data-skill="${names[0]}"]`)?.scrollIntoView({ block: "center", behavior: matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth" }));
  window.setTimeout(() => (marked.value = []), 4000);
});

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
// Removing deletes from the hub, so every device loses the skill: the
// question says so, and points at "這台不用" for this computer alone. The
// drawer closes first so the question is not hidden behind it; a cancel
// brings it back.
async function remove(names: string[], group?: string) {
  const back = selected.value;
  selected.value = null;
  await nextTick();
  const one = names.length === 1;
  const ok = await ask(
    one ? `移除 ${names[0]}？` : `移除 ${group ?? ""} 的 ${names.length} 個 skill？`,
    (one ? "" : `包括 ${names.join("、")}。`) + "會從 hub 刪掉，每台連到同一個 GitHub repo 的電腦都會一起移除。只是這台電腦不想用的話，打開 skill 改按「這台不用」就好。",
    one ? "移除" : `移除 ${names.length} 個`,
  );
  if (ok === null) selected.value = back;
  else doWork("remove", ["remove", ...names], one ? names[0]! : `${group ?? ""} 的 ${names.length} 個 skill`);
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
          @click="updateAll">更新 {{ waiting.length }} 個新版</Button>
        <Button v-else variant="outline" color="neutral" size="sm" :prefix-icon="Search" :loading="checking" @click="checkUpdates(true)">檢查更新</Button>
        <Button v-if="groups.some(([, i]) => foldable(i)) && !filter.trim()" variant="soft" color="neutral" size="sm" @click="toggleAll">{{ allOpen ? "全部收合" : "全部展開" }}</Button>
        <Button size="sm" :prefix-icon="Download" :loading="busy?.startsWith('安裝 ') ?? false" @click="openInstall">{{ busy?.startsWith("安裝 ") ? "安裝中…" : "安裝 skill" }}</Button>
      </div>
    </header>

    <Alert v-if="lost.length" id="lost" class="mb-4" color="warning" variant="soft" :icon="CircleQuestionMark" persistent
      :title="`${lost.length} 個 skill 來源不明：${lost.map((s) => s.name).join('、')}`"
      description="hub 裡有它們，但沒有記錄從哪裡來，多半是舊版 lss 安裝一整包時中途失敗留下的，所以沒辦法更新。接回來源之後就能照常更新。">
      <template #actions><Button size="sm" variant="outline" :prefix-icon="Link2" :disabled="!!busy" @click="openReattach">接回來源</Button></template>
    </Alert>
    <Alert v-if="blocked.length" id="blocked" class="mb-4" color="warning" variant="soft" :icon="TriangleAlert" persistent
      :title="`${blocked.length} 個 skill 沒有放進 ${blockedAgents}：${blocked.map((b) => b.skill).join('、')}`"
      description="這些 agent 的資料夾裡已經有同名的 skill，不是 lss 放的（可能是你自己或其他工具放的），lss 不會覆蓋，所以每次同步都會略過。選一種處理方式，這個提醒就會消失。">
      <template #actions>
        <Button size="sm" variant="outline" :disabled="!!busy" @click="takeOver">改用 hub 的版本（原本的先備份）</Button>
        <Button size="sm" variant="soft" color="neutral" :disabled="!!busy" @click="keepOwn">這台不用，保留原本的</Button>
        <div class="flex w-full flex-col gap-2">
          <div v-for="b in blocked" :key="b.skill" class="flex flex-wrap items-center gap-2">
            <span class="font-medium">{{ b.skill }}</span>
            <span class="text-sm opacity-70">{{ b.diff ? "和 hub 的版本不同" : "和 hub 的版本相同" }}</span>
            <Button size="sm" variant="outline" :disabled="!!busy" @click="replaceOne(b)">只換這個</Button>
          </div>
        </div>
      </template>
    </Alert>
    <Alert v-if="unmanaged.length" id="unmanaged" class="mb-4" color="info" variant="soft" :icon="Inbox" persistent
      :title="`${unmanaged.length} 個 skill 不是 lss 管的`"
      description="它們在這台電腦的 agent 資料夾裡，hub 沒有，lss 不會動它們。可以一次全部收進 hub 交給 lss 管（原本的先備份），也可以展開清單，一個一個「收進 hub」或「移到備份」。">
      <template #actions>
        <div class="flex w-full flex-col gap-2">
          <div class="flex flex-wrap items-center gap-2">
            <Button size="sm" :prefix-icon="Inbox" :disabled="!!busy" @click="adoptAll">全部收進 hub（{{ unmanaged.length }} 個）</Button>
            <Button size="sm" variant="soft" color="neutral" :disabled="!!busy" @click="showUnmanaged = !showUnmanaged">{{ showUnmanaged ? "收起清單" : "展開清單" }}</Button>
          </div>
          <div v-if="showUnmanaged" class="flex flex-col gap-2">
            <div v-for="u in unmanaged" :key="u.skill" class="flex flex-wrap items-center gap-2">
              <span class="font-medium">{{ u.skill }}</span>
              <span class="text-sm opacity-70">{{ agentsOf(u) }}</span>
              <Button size="sm" variant="outline" :disabled="!!busy" @click="adoptOne(u.skill)">收進 hub</Button>
              <Button size="sm" variant="soft" color="destructive" :disabled="!!busy" @click="dropOne(u.skill)">移到備份</Button>
            </div>
          </div>
        </div>
      </template>
    </Alert>
    <Table caption="Skills 與這台電腦的 agents：實心點代表已放進那個 agent" class="reach-table" variant="surface"
      :column-count="agents.length + 3" :empty="!groups.length"
      :empty-text="skills.length ? `沒有符合「${filter}」的 skill，換個關鍵字，或按 Esc 清除篩選。` : '還沒有任何 skill。按「安裝 skill」，貼上 anthropics/skills/skills/pdf 試試看。'">
      <template #header>
        <thead>
          <tr>
            <th scope="col">Skill</th>
            <th v-for="t in agents" :key="t.name" scope="col" class="agent" :title="t.label">{{ agentShort(t) }}</th>
            <th scope="col" class="status w-40">狀態</th>
            <th scope="col" class="act"><span class="sr-only">移除</span></th>
          </tr>
        </thead>
      </template>
      <tbody v-for="[repo, items] in groups" :key="repo">
        <tr v-if="!foldable(items) || isOpen(repo, items)" class="reach-group">
          <th scope="rowgroup" :colspan="agents.length + 2">
            <button v-if="foldable(items)" type="button" class="group-toggle" :aria-expanded="true" :disabled="!!filter.trim()" @click="toggle(repo, items)">
              <ChevronRight class="group-chevron" aria-hidden="true" /><span class="group-title" :data-kind="sourceOf(items).kind"><component :is="sourceOf(items).icon" class="group-icon" aria-hidden="true" /><span class="group-owner">{{ sourceOf(items).owner }}</span>{{ sourceOf(items).name }}</span><span class="group-count">{{ items.length }}</span><span class="group-hint">收合</span>
            </button>
            <span v-else class="group-title" :data-kind="sourceOf(items).kind"><span class="group-chevron-space" aria-hidden="true" /><component :is="sourceOf(items).icon" class="group-icon" aria-hidden="true" /><span class="group-owner">{{ sourceOf(items).owner }}</span>{{ sourceOf(items).name }}<span class="group-count">{{ items.length }}</span></span>
          </th>
          <td class="act">
            <button type="button" class="row-remove" :aria-label="`移除 ${sourceOf(items).name} 的 ${items.length} 個 skill`" :title="`移除整組（${items.length} 個）`" :disabled="!!busy" @click.stop="remove(items.map((s) => s.name), sourceOf(items).name)"><Trash2 /></button>
          </td>
        </tr>
        <tr v-else class="reach-group reach-folded" data-row @click="toggle(repo, items)">
          <th scope="rowgroup">
            <button type="button" class="group-toggle" :aria-expanded="false" @click.stop="toggle(repo, items)">
              <ChevronRight class="group-chevron" aria-hidden="true" /><span class="group-title" :data-kind="sourceOf(items).kind"><component :is="sourceOf(items).icon" class="group-icon" aria-hidden="true" /><span class="group-owner">{{ sourceOf(items).owner }}</span>{{ sourceOf(items).name }}</span><span class="group-count">{{ items.length }}</span><span class="group-hint">展開</span>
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
          <td class="act">
            <button type="button" class="row-remove" :aria-label="`移除 ${sourceOf(items).name} 的 ${items.length} 個 skill`" :title="`移除整組（${items.length} 個）`" :disabled="!!busy" @click.stop="remove(items.map((s) => s.name), sourceOf(items).name)"><Trash2 /></button>
          </td>
        </tr>
        <tr v-for="(s, i) in isOpen(repo, items) ? items : []" :key="s.name" class="reach-member" :data-last="i === items.length - 1 || undefined" data-row :data-skill="s.name" :data-fresh="marked.includes(s.name) || undefined" :aria-selected="selected === s.name" @click="select(s.name)">
          <th scope="row" class="font-normal">
            <span class="skill-line"><button type="button" class="skill-name" :aria-expanded="selected === s.name" @click.stop="select(s.name)">{{ s.name }}</button><span v-if="marked.includes(s.name)" class="fresh-tag">{{ markLabel }}</span></span>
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
          <td class="act">
            <button type="button" class="row-remove" :aria-label="`移除 ${s.name}`" title="移除" :disabled="!!busy" @click.stop="remove([s.name])"><Trash2 /></button>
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

  <Modal id="install" v-model="installing" title="安裝 skill" variant="surface" close-label="取消"
    description="從網址、電腦裡的資料夾或 zip 檔安裝。每次安裝前都會先做安全掃描。">
    <form id="install-form" class="grid gap-4" novalidate @submit.prevent="install()"
      @dragover.prevent="dragging = true" @dragleave.self="dragging = false" @drop.prevent="dropZip">
      <div class="seg" role="tablist" aria-label="從哪裡安裝">
        <button id="tab-url" type="button" role="tab" :aria-selected="tab === 'url'" aria-controls="pane-url" @click="tab = 'url'"><Link aria-hidden="true" />網址或資料夾</button>
        <button id="tab-zip" type="button" role="tab" :aria-selected="tab === 'zip'" aria-controls="pane-zip" @click="tab = 'zip'"><FileArchive aria-hidden="true" />zip 檔</button>
      </div>
      <div v-if="tab === 'url'" id="pane-url" role="tabpanel" aria-labelledby="tab-url">
        <Input id="install-src" v-model="src" label="網址或資料夾" placeholder="anthropics/skills/skills/pdf" required
          hint="GitHub 網址、owner/repo/資料夾，或電腦裡資料夾的完整路徑。repo 裡有很多個 skill 時，會先列出來讓你勾選。" />
      </div>
      <div v-else id="pane-zip" role="tabpanel" aria-labelledby="tab-zip" class="grid gap-2">
        <label class="drop" for="install-zip" :data-over="dragging || undefined" :data-has="!!zipFile || undefined">
          <input id="install-zip" type="file" accept=".zip,application/zip" class="sr-only" @change="takeZip(($event.target as HTMLInputElement).files?.[0])" />
          <template v-if="zipFile">
            <FileArchive class="drop-icon" aria-hidden="true" />
            <span class="drop-name">{{ zipFile.name }}</span>
            <span class="quiet text-sm">{{ size(zipFile.size) }} · 按這裡或拖另一個進來可以換</span>
          </template>
          <template v-else>
            <Upload class="drop-icon" aria-hidden="true" />
            <span class="drop-name">把 zip 拖進來</span>
            <span class="quiet text-sm">或按這裡從電腦選檔案</span>
          </template>
        </label>
        <p class="quiet text-xs">zip 裡可以有一個或好幾個 skill，每個 skill 是一個含 SKILL.md 的資料夾。之後要更新，再裝一次新的 zip 就好。</p>
        <p v-if="uploadError" class="text-sm text-balsa-destructive" role="alert">{{ uploadError }}</p>
      </div>
      <fieldset v-if="offered.length" class="grid gap-3">
        <legend class="mb-2 text-sm">這裡有 {{ offered.length }} 個 skill，勾選要安裝的（已選 {{ chosen.length }} 個）</legend>
        <div class="grid max-h-80 gap-3 overflow-y-auto pr-2">
          <Checkbox v-for="c in offered" :id="`pick-${c.name}`" :key="c.name" v-model="picked[c.name]" :label="c.name" :hint="c.description" />
        </div>
      </fieldset>
    </form>
    <template #footer="{ close }">
      <Button variant="outline" color="neutral" @click="close">取消</Button>
      <Button v-if="offered.length" variant="outline" :disabled="!!busy || uploading" @click="install(true)">全部安裝</Button>
      <Button :disabled="!ready || !!busy || (offered.length > 0 && !chosen.length)" :loading="uploading" @click="install()">
        {{ uploading ? "傳送 zip…" : offered.length ? `安裝選取的 ${chosen.length} 個` : "安裝" }}</Button>
    </template>
  </Modal>

  <Modal id="reattach" v-model="reattaching" title="接回來源" variant="surface" close-label="取消"
    description="lss 會先到你裝過的來源裡找同名的 skill。如果當初是從別的地方裝的，在下面填上它的位置。">
    <form id="reattach-form" class="grid gap-4" novalidate @submit.prevent="reattach">
      <Input id="reattach-src" v-model="reSrc" label="原本的位置（可以不填）" placeholder="例如 thedotmack/claude-mem" :disabled="!!reZip"
        hint="GitHub 網址、owner/repo 或電腦裡的資料夾。" />
      <div class="flex flex-wrap items-center gap-3 text-sm">
        <label class="drop-mini" for="reattach-zip">
          <input id="reattach-zip" type="file" accept=".zip,application/zip" class="sr-only" @change="reZip = ($event.target as HTMLInputElement).files?.[0] ?? null" />
          <FileArchive aria-hidden="true" />{{ reZip ? reZip.name : "或選一個 zip 檔" }}
        </label>
        <button v-if="reZip" type="button" class="quiet underline" @click="reZip = null">不用 zip</button>
      </div>
      <p class="quiet text-xs">內容跟來源一樣的，直接記下來源；不一樣的，會換成來源的版本（一樣先做安全掃描）。</p>
    </form>
    <template #footer="{ close }">
      <Button variant="outline" color="neutral" @click="close">取消</Button>
      <Button :disabled="!!busy" :prefix-icon="Link2" @click="reattach">{{ reSrc.trim() || reZip ? "從這裡接回" : "到裝過的來源找" }}</Button>
    </template>
  </Modal>

  <Drawer id="detail" :model-value="!!current" side="right" size="lg" variant="surface" close-label="關閉"
    :title="current?.name ?? ''" :description="current?.description || '沒有說明'" @update:model-value="(v) => !v && (selected = null)">
    <div v-if="current" class="grid gap-6">
      <div class="flex flex-wrap gap-2">
        <Button v-if="current.orphan" size="sm" :prefix-icon="Link2" :disabled="!!busy" @click="openReattach">接回來源</Button>
        <template v-if="current.source !== 'local' && !isZipSource(current)">
          <Button size="sm" :variant="current.update_to ? 'solid' : 'outline'" :prefix-icon="RefreshCw" :disabled="!!busy"
            @click="updateOne(current.name)">{{ current.update_to ? "更新到新版" : "更新" }}</Button>
          <Button size="sm" variant="outline" color="neutral" :prefix-icon="Pin" :disabled="!!busy"
            @click="run([current.pinned ? 'unpin' : 'pin', current.name], current.pinned ? '取消固定' : '固定版本', current.pinned ? '已取消固定，之後會跟著更新' : '已固定在目前版本')">{{ current.pinned ? "取消固定" : "固定版本" }}</Button>
        </template>
        <Button size="sm" variant="outline" color="neutral" :disabled="!!busy"
          @click="run([current.excluded ? 'include' : 'exclude', current.name], current.excluded ? '在這台使用' : '這台不用', current.excluded ? '這台電腦會使用 ' + current.name : '這台電腦不再使用 ' + current.name)">{{ current.excluded ? "在這台使用" : "這台不用" }}</Button>
        <Button size="sm" variant="outline" color="destructive" :disabled="!!busy" @click="remove([current.name])">移除</Button>
      </div>

      <dl class="grid grid-cols-[6rem_1fr] gap-x-4 gap-y-2 text-sm">
        <dt class="text-balsa-muted-foreground">來源</dt>
        <dd v-if="current.orphan">來源不明<span class="quiet mt-1 block text-xs">hub 裡有這個 skill，但沒有記錄它從哪裡來，多半是舊版 lss 安裝一整包時中途失敗留下的。從原來的地方重新安裝一次，就會接回來源，之後也能更新。</span></dd>
        <dd v-else-if="isZipSource(current)">zip 檔 <span class="font-mono">{{ repoOf(current) }}</span><span class="quiet mt-1 block text-xs">要更新的話，再安裝一次新版的 zip。</span></dd>
        <dd v-else class="break-all font-mono">{{ current.source === "local" ? "自己寫的" : repoOf(current) + (current.path ? "/" + current.path : "") }}{{ current.ref ? "@" + current.ref : "" }}</dd>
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
