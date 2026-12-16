<script setup lang="ts">
import { ref } from "vue";
import Input from "@/components/ui/Input.vue";
import Button from "@/components/ui/Button.vue";
import { busy, run } from "@/lss";
import Logo from "@/components/Logo.vue";

const repo = ref("");
const name = ref("");
const missing = ref(false);

function connect() {
  missing.value = !repo.value.trim();
  if (missing.value) return;
  const args = ["init", "--repo", repo.value.trim()];
  if (name.value.trim()) args.push("--name", name.value.trim());
  run(args, "連接 GitHub", "已連接 GitHub");
}
function local() {
  const args = ["init"];
  if (name.value.trim()) args.push("--name", name.value.trim());
  run(args, "建立本機資料夾", "準備好了");
}
</script>

<template>
  <main class="setup">
    <header>
      <Logo :size="52" class="setup-logo" />
      <h1 class="setup-title">裝一次 skill，<br>每台電腦都拿得到。</h1>
      <p class="page-lede setup-lede">skills 放在你自己的 GitHub repo。Mac 和 Windows 連到同一個 repo，裝一次就同步到 Claude Code、Codex、Gemini 等工具。</p>
    </header>

    <ol class="route-line setup-route" data-flow="still" data-remote="yes" aria-hidden="true">
      <li class="station" data-kind="here"><span class="dot" /><span class="station-name">這台電腦</span><span class="station-note">裝 skill 的地方</span></li>
      <li class="leg" />
      <li class="station" data-kind="hub"><span class="dot" /><span class="station-name">你的 GitHub repo</span><span class="station-note">保存每個 skill</span></li>
      <li class="leg leg-far" />
      <li class="station station-far"><span class="dot" /><span class="station-name">其他電腦</span><span class="station-note">拉取後就有</span></li>
    </ol>

    <form class="setup-form" novalidate @submit.prevent="connect">
      <Input id="setup-repo" v-model="repo" label="GitHub repo 網址" placeholder="https://github.com/你的帳號/my-skills"
        hint="先在 GitHub 建一個空的私有 repo；第二台電腦填同一個網址。"
        :status="missing ? 'unvalidated' : 'default'" :status-message="missing ? '請貼上 repo 網址，或選「先只在這台使用」。' : undefined" />
      <Input id="setup-name" v-model="name" label="這台電腦叫什麼" placeholder="例如 mac-mini、公司電腦（可留空）" />
      <div class="flex flex-wrap gap-3">
        <Button type="submit" :loading="!!busy">連接 GitHub 並開始</Button>
        <Button variant="outline" color="neutral" :disabled="!!busy" @click="local">先只在這台使用</Button>
      </div>
      <p class="quiet text-sm">私有 repo 需要 git 能登入 GitHub：裝好 GitHub CLI 後執行 gh auth login。Windows 的 Git for Windows 通常會自動跳出登入視窗。</p>
    </form>
  </main>
</template>
