<script setup lang="ts">
import { computed } from "vue";
import Table from "@/components/ui/Table.vue";
import Badge from "@/components/ui/Badge.vue";
import { OS, state } from "@/lss";

// this device first
const devices = computed(() => {
  const st = state.value;
  if (!st?.device) return [];
  return [st.device, ...st.devices.filter((d) => d.id !== st.device!.id)];
});
const on = (d: (typeof devices.value)[number]) => Object.entries(d.targets ?? {}).filter(([, t]) => t.enabled).map(([n]) => n);
</script>

<template>
  <section aria-labelledby="devices-title" class="grid gap-6">
    <header>
      <h1 id="devices-title" class="font-balsa-title text-3xl font-semibold">電腦 <span class="text-balsa-muted-foreground">{{ devices.length }}</span></h1>
      <p class="mt-1 max-w-2xl text-balsa-muted-foreground">連到同一個 GitHub repo 的電腦。每台的設定各存一個檔案，兩台同時修改也不會衝突。</p>
    </header>

    <Table caption="連到這個 hub 的電腦" variant="surface" :column-count="3">
      <template #header><thead><tr><th scope="col">名稱</th><th scope="col">系統</th><th scope="col">Agents 與例外</th></tr></thead></template>
      <tbody>
        <tr v-for="(d, i) in devices" :key="d.id">
          <th scope="row" class="font-medium">
            {{ d.name }} <Badge v-if="i === 0" color="primary" size="sm">這台</Badge>
            <Badge v-if="state?.auto_update?.device === d.id" color="info" variant="soft" size="sm">負責自動更新</Badge>
          </th>
          <td>{{ OS[d.os] || d.os }} {{ d.arch }}<span v-if="d.auto_push">，自動推送</span></td>
          <td>
            <span class="flex flex-wrap gap-1">
              <Badge v-for="n in on(d)" :key="n" color="secondary" variant="outline" size="sm">{{ n }}</Badge>
              <Badge v-if="!on(d).length" color="secondary" variant="outline" size="sm">沒有啟用 agent</Badge>
              <Badge v-for="n in d.exclude ?? []" :key="'x' + n" color="warning" variant="soft" size="sm">不用 {{ n }}</Badge>
            </span>
          </td>
        </tr>
      </tbody>
    </Table>
  </section>
</template>
