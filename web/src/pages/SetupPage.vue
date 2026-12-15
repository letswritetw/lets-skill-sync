<script setup lang="ts">
import { ref } from "vue";
import Card from "@/components/ui/Card.vue";
import Input from "@/components/ui/Input.vue";
import Button from "@/components/ui/Button.vue";
import Alert from "@/components/ui/Alert.vue";
import { busy, run } from "@/lss";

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
  <main class="mx-auto grid min-h-screen max-w-2xl content-center gap-8 px-6 py-12">
    <header class="grid gap-3">
      <p class="text-sm text-balsa-muted-foreground">lets-skill-sync</p>
      <h1 class="font-balsa-title text-4xl font-semibold leading-tight">一次安裝 skill，<br>每台電腦、每個 AI 工具都拿得到。</h1>
      <p class="text-balsa-muted-foreground">lss 把 skills 放在你自己的 GitHub repo。Mac、Windows 都連到同一個 repo，裝一次就同步到 Claude Code、Codex、Gemini 等工具。</p>
    </header>

    <Card variant="surface" padding="lg">
      <form class="grid gap-5" novalidate @submit.prevent="connect">
        <Input id="setup-repo" v-model="repo" label="GitHub repo 網址" placeholder="https://github.com/你的帳號/my-skills"
          hint="先在 GitHub 建一個空的私有 repo；第二台電腦填同一個網址。"
          :status="missing ? 'unvalidated' : 'default'" :status-message="missing ? '請貼上 repo 網址，或選「先只在這台使用」。' : undefined" />
        <Input id="setup-name" v-model="name" label="這台電腦叫什麼" placeholder="例如 mac-mini、公司電腦（可留空）" />
        <div class="flex flex-wrap gap-3">
          <Button type="submit" :loading="!!busy">連接 GitHub 並開始</Button>
          <Button variant="outline" color="neutral" :disabled="!!busy" @click="local">先只在這台使用</Button>
        </div>
      </form>
    </Card>

    <Alert id="setup-auth" color="info" variant="soft" title="私有 repo 需要 git 能登入 GitHub"
      description="裝好 GitHub CLI 後執行 gh auth login。Windows 的 Git for Windows 通常會自動跳出登入視窗。" />
  </main>
</template>
