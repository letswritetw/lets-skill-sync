<script setup lang="ts">
import { computed, ref } from "vue";
import { Eye, HeartPulse, ShieldCheck } from "@lucide/vue";
import Switch from "@/components/ui/Switch.vue";
import Select from "@/components/ui/Select.vue";
import Button from "@/components/ui/Button.vue";
import { OS, appearance, applyAppearance, busy, run, state, type Appearance } from "@/lss";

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
      <dt>GitHub</dt><dd class="mono break-all">{{ st.remote || "尚未連接" }}</dd>
    </dl>
  </section>
</template>
