<script setup lang="ts">
import { computed, ref } from "vue";
import { Eye, GitBranch, HeartPulse, PenLine, Power, ShieldCheck } from "@lucide/vue";
import Switch from "@/components/ui/Switch.vue";
import Select from "@/components/ui/Select.vue";
import Button from "@/components/ui/Button.vue";
import Input from "@/components/ui/Input.vue";
import Modal from "@/components/ui/Modal.vue";
import { OS, appearance, applyAppearance, busy, exec, log, quitUI, run, state, toast, type Appearance } from "@/lss";

const st = computed(() => state.value!);
const every = ref("30m");
const looks = [
  { value: "system", label: "跟系統一樣" },
  { value: "light", label: "亮色" },
  { value: "dark", label: "深色" },
];
const pulls = [
  { value: "15m", label: "每 15 分鐘" },
  { value: "30m", label: "每 30 分鐘" },
  { value: "1h", label: "每小時" },
  { value: "3h", label: "每 3 小時" },
];
const updates = [
  { value: "24h", label: "每天" },
  { value: "168h", label: "每週" },
];
const au = computed(() => st.value.auto_update);
const auEvery = ref(au.value?.every === "168h" ? "168h" : "24h");
const auHint = computed(() => {
  if (!au.value) return "打開後由這台電腦定時去 GitHub 抓 skills 的新版，掃描後推送給其他電腦。只需要一台負責。";
  if (au.value.mine) return `由這台電腦負責，${au.value.every === "168h" ? "每週" : "每天"}在背景拉取時檢查一次。`;
  return `目前由「${au.value.name}」負責。在這裡打開會改由這台負責。`;
});

// changing the GitHub repo the hub syncs through
const editing = ref(false);
const url = ref("");
const urlError = ref("");
const conflict = ref(false);
function editRemote() {
  url.value = st.value.remote ?? "";
  urlError.value = "";
  conflict.value = false;
  editing.value = true;
}
async function saveRemote(replace = false) {
  const u = url.value.trim();
  urlError.value = "";
  if (!u) {
    urlError.value = "請填上 GitHub repo 的網址。";
    return;
  }
  if (u === st.value.remote) {
    editing.value = false;
    return;
  }
  const o = await exec(["remote", u, ...(replace ? ["--replace"] : [])], replace ? "改用那邊的 skills" : "修改 GitHub 網址");
  if (!o) return;
  log.open = false;
  const r = o.report?.remote;
  if (r === "conflict") {
    conflict.value = true;
    return;
  }
  if (!o.ok) {
    urlError.value = o.errorZh ?? "沒有改成功。";
    return;
  }
  editing.value = false;
  if (r === "moved") toast("已經搬到新的 repo", "success", "這台的 skills 都推上去了。其他電腦請到設定頁改成同一個網址。");
  else if (r === "replaced") toast("已經改用那邊的 skills", "success", `這台原本的 hub 備份在 ${o.report?.backup ?? "~/.lss/backups"}。`);
  else toast("已經改好網址", "success", "這個 repo 跟原本是同一份紀錄，skills 不會變。");
}

function schedule(on: boolean) {
  run(on ? ["schedule", "on", "--every", every.value] : ["schedule", "off"], on ? "開啟背景拉取" : "關閉背景拉取", on ? "已開啟背景拉取" : "已關閉背景拉取");
}
function scheduleEvery(v: string) {
  every.value = v;
  if (st.value.schedule) run(["schedule", "on", "--every", v], "變更拉取間隔", "已更新拉取間隔");
}
function autoUpdate(on: boolean) {
  run(["config", "auto-update", on ? auEvery.value : "off"], on ? "開啟自動更新" : "關閉自動更新", on ? "這台電腦會定時更新 skills" : "已關閉自動更新");
}
function autoUpdateEvery(v: string) {
  auEvery.value = v;
  if (au.value?.mine) run(["config", "auto-update", v], "變更自動更新頻率", "已更新自動更新頻率");
}
</script>

<template>
  <section aria-labelledby="settings-title" class="max-w-4xl">
    <header class="page-head">
      <div>
        <h1 id="settings-title" class="page-title">設定</h1>
        <p class="page-lede">三個自動化都打開，任何一台電腦的變更和 skills 的新版，其他電腦會在下一次背景拉取時跟上。</p>
      </div>
    </header>

    <h2 class="section-title mb-1">外觀</h2>
    <div class="mb-14">
      <div class="setting">
        <div>
          <p class="font-semibold">亮色或深色</p>
          <p class="quiet text-sm">「跟系統一樣」會隨 macOS／Windows 的深色模式自動切換。只存在這台電腦的瀏覽器。</p>
        </div>
        <span class="label-sr block w-44">
          <Select id="appearance" label="外觀" :options="looks" :model-value="appearance" size="sm"
            @update:model-value="(v) => applyAppearance(String(v) as Appearance)" />
        </span>
      </div>
    </div>

    <h2 class="section-title mb-1">GitHub 同步</h2>
    <div class="mb-14">
      <div class="setting">
        <div class="min-w-0">
          <p class="font-semibold">同步用的 repo</p>
          <p class="mono text-sm break-all">{{ st.remote || "尚未連接" }}</p>
          <p class="quiet text-sm">每台電腦都透過這個 GitHub repo 交換 skills。換網址只改這台，其他電腦要各自改成同一個。</p>
        </div>
        <Button size="sm" variant="outline" color="neutral" :prefix-icon="PenLine" :disabled="!!busy" @click="editRemote">修改</Button>
      </div>
    </div>

    <h2 class="section-title mb-1">自動同步</h2>
    <div class="mb-14">
      <div class="setting">
        <Switch id="auto-push" :model-value="!!st.device?.auto_push" label="變更後自動推送" hint="安裝、更新、移除 skill 之後，馬上推到 GitHub。"
          :disabled="!!busy" @update:model-value="(v) => run(['config', 'auto-push', v ? 'on' : 'off'], '自動推送', v ? '之後的變更會自動推送' : '已關閉自動推送')" />
      </div>
      <div class="setting">
        <Switch id="schedule" :model-value="st.schedule" label="背景自動拉取" hint="用系統排程定時拉取並部署，紀錄寫在 ~/.lss/logs/pull.log。"
          :disabled="!!busy" @update:model-value="schedule" />
        <Select id="schedule-every" label="拉取間隔" :options="pulls" :model-value="every" size="sm" class="w-44"
          :disabled="!!busy" @update:model-value="(v) => scheduleEvery(String(v))" />
      </div>
      <div class="setting">
        <Switch id="auto-update" :model-value="!!au?.mine" label="自動更新 skills" :hint="auHint"
          :disabled="!!busy" @update:model-value="autoUpdate" />
        <Select id="auto-update-every" label="檢查頻率" :options="updates" :model-value="auEvery" size="sm" class="w-44"
          :disabled="!!busy" @update:model-value="(v) => autoUpdateEvery(String(v))" />
      </div>
    </div>

    <h2 class="section-title mb-1">檢查</h2>
    <div class="mb-14">
      <div class="setting">
        <div>
          <p class="font-semibold">遇到問題時</p>
          <p class="quiet text-sm">健康檢查會說明缺什麼、怎麼修；掃描會找出 skills 裡有風險的指令與隱藏文字。</p>
        </div>
        <div class="flex flex-wrap gap-2">
          <Button size="sm" :prefix-icon="HeartPulse" :disabled="!!busy" @click="run(['doctor'], '健康檢查')">健康檢查</Button>
          <Button size="sm" variant="outline" color="neutral" :prefix-icon="ShieldCheck" :disabled="!!busy" @click="run(['audit'], '掃描全部 skills')">掃描全部 skills</Button>
          <Button size="sm" variant="outline" color="neutral" :prefix-icon="Eye" :disabled="!!busy" @click="run(['status'], '和 GitHub 比對')">和 GitHub 比對</Button>
        </div>
      </div>
    </div>

    <h2 class="section-title mb-4">這台電腦</h2>
    <dl class="facts">
      <dt>名稱</dt><dd>{{ st.device?.name }}（{{ OS[st.device?.os ?? ""] || st.device?.os }}）</dd>
      <dt>lss 版本</dt><dd class="mono">{{ st.version }}</dd>
      <dt>本機資料夾</dt><dd class="mono break-all">{{ st.hub }}</dd>
    </dl>
    <div class="setting mt-6">
      <div>
        <p class="font-semibold">關閉 lss</p>
        <p class="quiet text-sm">lss 在背景執行，沒有終端機視窗。用完可以在這裡關掉；背景拉取和自動更新是系統排程，關掉介面也照常運作。</p>
      </div>
      <Button size="sm" variant="outline" color="neutral" :prefix-icon="Power" :disabled="!!busy" @click="quitUI">關閉 lss</Button>
    </div>
  </section>

  <Modal id="remote" v-model="editing" :title="conflict ? '那個 repo 裡已經有 skills' : '修改 GitHub 網址'" variant="surface" close-label="取消"
    :description="conflict ? '' : 'repo 改名或搬家、或想換一個新的 repo 時用。lss 會先確認連得到，再看裡面有什麼。'">
    <form v-if="!conflict" id="remote-form" class="grid gap-4" novalidate @submit.prevent="saveRemote()">
      <Input id="remote-url" v-model="url" label="GitHub repo 網址" placeholder="https://github.com/you/my-skills.git" required
        :status="urlError ? 'unvalidated' : 'default'" :status-message="urlError || undefined" hint="空的 repo：這台的 skills 會整份搬過去。同一份紀錄（例如改名）：只換網址。" />
    </form>
    <div v-else class="grid gap-3 text-sm">
      <p class="mono break-all">{{ url.trim() }}</p>
      <p>這個 repo 裡已經有另一套 skills，跟這台的不是同一份紀錄，所以沒有改。</p>
      <p>如果要改用那邊的 skills：這台目前的 hub 會先完整備份到 <span class="mono">~/.lss/backups</span>，再換成那個 repo 的內容，各個 agent 會跟著更新。</p>
      <p class="quiet">不確定的話，先按「回去改網址」，或換一個空的 repo。</p>
    </div>
    <template #footer="{ close }">
      <template v-if="!conflict">
        <Button variant="outline" color="neutral" @click="close">取消</Button>
        <Button :disabled="!!busy" :prefix-icon="GitBranch" @click="saveRemote()">{{ busy ? "確認中…" : "改用這個網址" }}</Button>
      </template>
      <template v-else>
        <Button variant="outline" color="neutral" @click="conflict = false">回去改網址</Button>
        <Button color="destructive" :disabled="!!busy" @click="saveRemote(true)">改用那邊的 skills（先備份）</Button>
      </template>
    </template>
  </Modal>
</template>
