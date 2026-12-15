<script setup lang="ts">
import { computed, ref } from "vue";
import { RefreshCw } from "@lucide/vue";
import Input from "@/components/ui/Input.vue";
import Button from "@/components/ui/Button.vue";
import Table from "@/components/ui/Table.vue";
import Badge from "@/components/ui/Badge.vue";
import CodeBlock from "@/components/ui/CodeBlock.vue";
import { busy, run, state } from "@/lss";

const project = computed(() => state.value?.project);
const src = ref("");

function install() {
  const s = src.value.trim();
  if (s) run(["-p", "install", s, "--all"], "安裝到專案：" + s, "已安裝到專案");
}
</script>

<template>
  <section aria-labelledby="project-title" class="grid gap-6">
    <header>
      <h1 id="project-title" class="font-balsa-title text-3xl font-semibold">專案 skills <span v-if="project" class="text-balsa-muted-foreground">{{ project.skills.length }}</span></h1>
      <p v-if="project" class="mt-1 max-w-2xl text-balsa-muted-foreground">
        存在 <CodeBlock :code="project.root + '/.lss'" layout="inline" :copyable="false" />，並複製到 {{ project.targets.join("、") }} 的專案資料夾。跟程式碼一起 commit，隊友不裝 lss 也能用。
      </p>
      <p v-else class="mt-1 max-w-2xl text-balsa-muted-foreground">讓 skills 跟著程式碼走，適合團隊共用。在終端機切到專案資料夾，執行下面的指令，再從那裡執行 lss，這一頁就會顯示那個專案的 skills。</p>
    </header>

    <CodeBlock v-if="!project" code="lss init -p" label="在專案資料夾執行" language="shell" />

    <template v-else>
      <form class="flex flex-wrap items-end gap-3" novalidate @submit.prevent="install">
        <Input id="pinstall-src" v-model="src" label="安裝到這個專案" placeholder="anthropics/skills/skills/frontend-design" class="min-w-72 flex-1" />
        <Button type="submit" :disabled="!src.trim() || !!busy">安裝</Button>
      </form>

      <Table caption="這個專案的 skills" variant="surface" density="compact" :column-count="2"
        :empty="!project.skills.length" empty-text="這個專案還沒有 skill。在上面貼來源，裝好的 skill 會跟著程式碼一起 commit。">
        <template #header><thead><tr><th scope="col">名稱</th><th scope="col">說明</th></tr></thead></template>
        <tbody>
          <tr v-for="s in project.skills" :key="s.name">
            <th scope="row" class="font-medium">{{ s.name }}
              <Badge v-if="s.high" color="destructive" size="sm">{{ s.high }} 項高風險</Badge>
            </th>
            <td class="text-balsa-muted-foreground">{{ s.description || "沒有說明" }}</td>
          </tr>
        </tbody>
      </Table>

      <div><Button variant="outline" color="neutral" :prefix-icon="RefreshCw" :disabled="!!busy" @click="run(['-p', 'sync'], '重新部署到專案資料夾', '已重新部署到專案資料夾')">重新部署到專案資料夾</Button></div>
    </template>
  </section>
</template>
