<script setup lang="ts">
import { computed } from "vue";
import { Eye, RefreshCw } from "@lucide/vue";
import Table from "@/components/ui/Table.vue";
import Switch from "@/components/ui/Switch.vue";
import Select from "@/components/ui/Select.vue";
import Button from "@/components/ui/Button.vue";
import Badge from "@/components/ui/Badge.vue";
import CodeBlock from "@/components/ui/CodeBlock.vue";
import { ask, busy, run, state, type Target } from "@/lss";

const targets = computed(() => state.value?.targets ?? []);
const modes = [
  { value: "inherit", label: "跟這台電腦的設定" },
  { value: "auto", label: "自動" },
  { value: "link", label: "連結" },
  { value: "copy", label: "複製" },
];

function toggle(t: Target, on: boolean) {
  run(["targets", on ? "enable" : "disable", t.name], (on ? "開啟 " : "關閉 ") + t.label, on ? "已開啟，skills 已部署過去" : "已關閉");
}
function mode(t: Target, v: string) {
  run(["targets", "mode", v === "inherit" ? "default" : v, t.name], "變更放置方式", "已更新放置方式");
}
async function move(t: Target) {
  const v = await ask(`${t.label} 的 skills 資料夾`, "只改這台電腦。輸入 default 會還原成預設位置。", "儲存", t.path);
  if (v) run(["targets", "path", t.name, v], "變更資料夾位置", "已更新資料夾位置");
}
</script>

<template>
  <section aria-labelledby="agents-title" class="grid gap-6">
    <header>
      <h1 id="agents-title" class="font-balsa-title text-3xl font-semibold">Agents</h1>
      <p class="mt-1 max-w-2xl text-balsa-muted-foreground">這台電腦要把 skills 交給哪些 AI 工具。每台電腦各自決定，不會影響其他電腦。</p>
    </header>

    <Table caption="這台電腦的 agents" variant="surface" :column-count="3">
      <template #header>
        <thead><tr><th scope="col">Agent</th><th scope="col">skills 資料夾</th><th scope="col">放置方式</th></tr></thead>
      </template>
      <tbody>
        <tr v-for="t in targets" :key="t.name">
          <th scope="row" class="align-top">
            <Switch :id="`target-${t.name}`" :model-value="t.enabled" :label="t.label" :hint="t.detected ? '這台有安裝' : '沒偵測到'"
              :disabled="!!busy" @update:model-value="(v) => toggle(t, v)" />
          </th>
          <td class="align-top">
            <span class="flex flex-wrap items-center gap-2">
              <CodeBlock :code="t.path" layout="inline" :copyable="false" />
              <Badge v-if="t.custom" color="secondary" variant="outline" size="sm">自訂</Badge>
              <Button size="sm" variant="outline" color="neutral" :disabled="!!busy" @click="move(t)">變更</Button>
            </span>
          </td>
          <td class="align-top">
            <Select :id="`mode-${t.name}`" :label="`${t.label} 的放置方式`" :options="modes" size="sm" :model-value="t.mode || 'inherit'"
              :disabled="!!busy" @update:model-value="(v) => mode(t, String(v))" />
          </td>
        </tr>
      </tbody>
    </Table>

    <div class="flex flex-wrap gap-2">
      <Button :prefix-icon="RefreshCw" :disabled="!!busy" @click="run(['sync'], '重新部署', '已重新部署到每個 agent')">重新部署</Button>
      <Button variant="outline" color="neutral" :prefix-icon="Eye" :disabled="!!busy" @click="run(['sync', '--dry-run'], '先看會改什麼')">先看會改什麼</Button>
    </div>
    <p class="text-sm text-balsa-muted-foreground">「自動」在 macOS 用捷徑連結、在 Windows 用 junction，兩種都不行時改成複製檔案。</p>
  </section>
</template>
