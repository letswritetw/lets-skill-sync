<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import {
  ArrowDownToLine, ArrowUpFromLine, Bot, Boxes, Download, FolderGit2, HeartPulse, Laptop, PenLine,
  RefreshCw, Search, Settings, ShieldCheck, Upload,
} from "@lucide/vue";
import BalsaThemeProvider from "@/components/ui/BalsaThemeProvider.vue";
import Sidebar, { type SidebarGroup } from "@/components/ui/Sidebar.vue";
import Alert from "@/components/ui/Alert.vue";
import Button from "@/components/ui/Button.vue";
import Modal from "@/components/ui/Modal.vue";
import Input from "@/components/ui/Input.vue";
import CodeBlock from "@/components/ui/CodeBlock.vue";
import CommandMenu from "@/components/ui/CommandMenu.vue";
import ToastViewport from "@/components/ui/ToastViewport.vue";
import Kbd from "@/components/ui/Kbd.vue";
import Spinner from "@/components/ui/Spinner.vue";
import type { CommandGroup, CommandItem } from "@/components/ui/command";
import { balsaTheme } from "@/themes/balsa";
import { busy, checkRelease, checkUpdates, log, release, skipRelease, updateSelf, offline, prompt, refresh, run, state, toasts, when } from "@/lss";
import SetupPage from "@/pages/SetupPage.vue";
import SkillsPage from "@/pages/SkillsPage.vue";
import AgentsPage from "@/pages/AgentsPage.vue";
import ProjectPage from "@/pages/ProjectPage.vue";
import DevicesPage from "@/pages/DevicesPage.vue";
import SettingsPage from "@/pages/SettingsPage.vue";

const page = ref("skills");
const palette = ref(false);
const skills = ref<InstanceType<typeof SkillsPage>>();
const isMac = /Mac|iPhone|iPad/.test(navigator.platform);

const nav = computed<readonly SidebarGroup[]>(() => {
  const st = state.value;
  const waiting = st?.skills.filter((s) => s.update_to).length ?? 0;
  return [{
    id: "main",
    items: [
      { id: "skills", label: "Skills", icon: Boxes, badge: waiting ? `${waiting} 新版` : String(st?.skills.length ?? "") },
      { id: "agents", label: "Agents", icon: Bot, badge: String(st?.targets.filter((t) => t.enabled).length ?? "") },
      { id: "project", label: "專案 skills", icon: FolderGit2 },
      { id: "devices", label: "電腦", icon: Laptop, badge: String(st?.devices.length ?? "") },
      { id: "settings", label: "設定", icon: Settings },
    ],
  }];
});

// The sync verdict: one sentence and the one action that resolves it.
const sync = computed(() => {
  const st = state.value!;
  if (busy.value) return { color: "info" as const, title: busy.value + "…", text: "完成後會通知你。", acts: [] };
  if (!st.remote) return { color: "neutral" as const, title: "只存在這台電腦", text: "連接 GitHub 之後，其他電腦才拿得到這些 skills。在終端機執行 lss init --repo <網址>。", acts: [] };
  const push = { label: "推送", icon: ArrowUpFromLine, args: ["push"], done: "已推送到 GitHub" };
  const pull = { label: "拉取", icon: ArrowDownToLine, args: ["pull"], done: "已從 GitHub 拉取並部署" };
  if (!st.pushed) return { color: "warning" as const, title: "還沒推送過", text: "推送之後，其他電腦就能拉取。", acts: [push] };
  if (st.behind) return { color: "info" as const, title: `GitHub 上有 ${st.behind} 項更新`, text: "其他電腦有新的變更。", acts: st.ahead || st.dirty ? [pull, push] : [pull] };
  if (st.ahead || st.dirty) return { color: "warning" as const, title: st.ahead ? `有 ${st.ahead} 項變更還沒推送` : "有變更還沒推送", text: "推送之後，其他電腦下次拉取就會跟上。", acts: [push, pull] };
  return { color: "success" as const, title: "每台電腦都一樣", text: st.last_sync ? `上次部署 ${when(st.last_sync)}` : "和 GitHub 一致。", acts: [pull] };
});

const go = (id: string) => () => (page.value = id);
const cmd = (args: string[], label: string, done?: string) => () => run(args, label, done);
const actions = computed(() => {
  const st = state.value;
  const items: (CommandItem & { act: () => void })[] = [
    { id: "install", label: "安裝 skill", icon: Download, act: () => { page.value = "skills"; skills.value?.openInstall(); } },
    { id: "new", label: "寫一個新的 skill", icon: PenLine, act: () => { page.value = "skills"; skills.value?.newSkill(); } },
    { id: "check", label: "檢查更新", icon: RefreshCw, act: () => checkUpdates(true) },
    { id: "update", label: "全部更新", icon: RefreshCw, act: cmd(["update"], "全部更新", "已全部更新到最新版本") },
    { id: "sync", label: "重新部署", icon: RefreshCw, act: cmd(["sync"], "重新部署", "已重新部署到每個 agent") },
    { id: "doctor", label: "健康檢查", icon: HeartPulse, act: cmd(["doctor"], "健康檢查") },
    { id: "audit", label: "掃描全部 skills", icon: ShieldCheck, act: cmd(["audit"], "掃描全部 skills") },
  ];
  if (st?.remote) items.push(
    { id: "push", label: "推送到 GitHub", icon: Upload, act: cmd(["push"], "推送到 GitHub", "已推送到 GitHub") },
    { id: "pull", label: "從 GitHub 拉取", icon: ArrowDownToLine, act: cmd(["pull"], "從 GitHub 拉取", "已從 GitHub 拉取並部署") },
  );
  const pages = nav.value[0]!.items.map((i) => ({ id: "page-" + i.id, label: "前往 " + i.label, icon: i.icon, act: go(i.id) }));
  const found = (st?.skills ?? []).map((s) => ({
    id: "skill-" + s.name, label: s.name, keywords: [s.description ?? ""], icon: Boxes,
    act: () => { page.value = "skills"; skills.value?.select(s.name); },
  }));
  return { items, pages, found };
});
const groups = computed<readonly CommandGroup[]>(() => [
  { id: "actions", label: "指令", items: actions.value.items },
  { id: "pages", label: "頁面", items: actions.value.pages },
  { id: "skills", label: "Skills", items: actions.value.found },
]);
function choose(item: CommandItem) {
  const a = actions.value;
  [...a.items, ...a.pages, ...a.found].find((x) => x.id === item.id)?.act();
}

function answer(ok: boolean) {
  prompt.open = false;
  prompt.resolve(ok ? prompt.value.trim() : null);
}

onMounted(async () => {
  await refresh();
  checkUpdates();
  checkRelease();
});

const openNotes = (v: string) => window.open(`https://github.com/letswritetw/lets-skill-sync/releases/tag/${v}`, "_blank", "noopener");
</script>

<template>
  <BalsaThemeProvider :theme="balsaTheme">
    <div v-if="offline" class="mx-auto max-w-xl px-6 py-[12vh]">
      <Alert id="offline" color="destructive" title="連不上 lss" :description="`${offline}。回到終端機重新執行 lss，用它印出的新網址打開。`" persistent />
    </div>

    <div v-else-if="!state" class="grid min-h-screen place-items-center"><Spinner label="讀取中" /></div>

    <SetupPage v-else-if="!state.initialized" />

    <div v-else class="flex min-h-screen flex-col items-start gap-4 p-3 lg:flex-row lg:items-stretch lg:gap-0 lg:p-0">
      <Sidebar id="nav" v-model="page" label="lets-skill-sync" :groups="nav" variant="surface" collapsible="rail"
        mobile-breakpoint-label="選單" class="lg:sticky lg:top-0 lg:h-screen">
        <template #header="{ collapsed }">
          <p v-if="!collapsed" class="px-2 font-balsa-title text-lg font-semibold">lets-skill-sync</p>
        </template>
        <template #footer="{ collapsed }">
          <Button v-if="!collapsed" variant="outline" color="neutral" size="sm" :prefix-icon="Search" class="w-full" @click="palette = true">
            找 skill 或指令 <Kbd :keys="isMac ? ['⌘', 'K'] : ['Ctrl', 'K']" size="sm" />
          </Button>
          <p v-if="!collapsed" class="mt-2 px-2 text-xs text-balsa-muted-foreground">lss {{ state.version }}</p>
        </template>
      </Sidebar>

      <main class="w-full min-w-0 flex-1 px-3 py-2 lg:px-10 lg:py-6">
        <Alert v-if="release && !release.done" id="release" class="mb-4" color="info" :title="`lss ${release.version} 推出了`"
          :description="`你現在用的是 ${state.version}。更新只換掉 lss 程式本身，hub 裡的 skill 和設定都不受影響。`" persistent>
          <template #actions>
            <Button size="sm" :prefix-icon="Download" :disabled="!!busy" @click="updateSelf">更新</Button>
            <Button variant="outline" size="sm" @click="openNotes(release.version)">看改了什麼</Button>
            <Button variant="soft" color="neutral" size="sm" @click="skipRelease">略過這一版</Button>
          </template>
        </Alert>
        <Alert v-else-if="release?.done === 'restart'" id="release" class="mb-4" color="success" :title="`已更新到 ${release.version}`"
          description="這個視窗還在跑舊版。關掉執行 lss 的終端機視窗（或結束 lss），再開一次 lss 就會用新版。" persistent />
        <Alert v-else-if="release?.done === 'installer'" id="release" class="mb-4" color="success" :title="`已打開 ${release.version} 安裝程式`"
          description="照著 macOS 安裝程式的步驟裝完，再重新開一次 lss 就會用新版。" persistent />
        <Alert id="sync" class="mb-8" :color="sync.color" :title="sync.title" :description="sync.text" persistent>
          <template v-if="sync.acts.length" #actions>
            <Button v-for="(a, i) in sync.acts" :key="a.label" :variant="i ? 'outline' : 'solid'" size="sm" :prefix-icon="a.icon"
              :disabled="!!busy" @click="run(a.args, a.label === '推送' ? '推送到 GitHub' : '從 GitHub 拉取', a.done)">{{ a.label }}</Button>
          </template>
        </Alert>

        <div v-show="page === 'skills'"><SkillsPage ref="skills" /></div>
        <AgentsPage v-if="page === 'agents'" />
        <ProjectPage v-if="page === 'project'" />
        <DevicesPage v-if="page === 'devices'" />
        <SettingsPage v-if="page === 'settings'" />
      </main>
    </div>

    <CommandMenu id="palette" v-model="palette" mode="dialog" label="找 skill 或指令" title="找 skill 或指令"
      placeholder="輸入 skill 名稱或想做的事" :groups="groups" @select="choose">
      <template #empty>找不到符合的項目。</template>
    </CommandMenu>

    <Modal id="log" v-model="log.open" :title="log.title" size="lg" variant="surface" close-label="關閉">
      <div class="grid gap-4">
        <Alert v-if="log.zh" id="log-zh" color="destructive" variant="soft" title="原因" :description="log.zh" persistent />
        <CodeBlock :code="log.text" :label="log.zh ? '英文原文' : '輸出'" language="text" wrap :collapsed-lines="24" />
      </div>
    </Modal>

    <Modal id="prompt" :model-value="prompt.open" :title="prompt.title" :description="prompt.text" variant="surface" close-label="取消"
      @update:model-value="(v) => !v && answer(false)">
      <form v-if="prompt.input" id="prompt-form" novalidate @submit.prevent="answer(true)">
        <Input id="prompt-input" v-model="prompt.value" :label="prompt.title" />
      </form>
      <template #footer>
        <Button variant="outline" color="neutral" @click="answer(false)">取消</Button>
        <Button :color="prompt.ok === '移除' || prompt.ok === '收進來' ? 'destructive' : 'primary'" @click="answer(true)">{{ prompt.ok }}</Button>
      </template>
    </Modal>

    <ToastViewport v-model="toasts" label="通知" />
  </BalsaThemeProvider>
</template>
