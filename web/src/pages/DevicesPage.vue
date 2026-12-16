<script setup lang="ts">
import { computed } from "vue";
import Badge from "@/components/ui/Badge.vue";
import { OS, remoteName, state } from "@/lss";

// this device first
const devices = computed(() => {
  const st = state.value;
  if (!st?.device) return [];
  return [st.device, ...st.devices.filter((d) => d.id !== st.device!.id)];
});
const on = (d: (typeof devices.value)[number]) => Object.entries(d.targets ?? {}).filter(([, t]) => t.enabled).map(([n]) => n);
const label = (n: string) => state.value?.targets.find((t) => t.name === n)?.label ?? n;
</script>

<template>
  <section aria-labelledby="devices-title">
    <header class="page-head">
      <div>
        <h1 id="devices-title" class="page-title">電腦<span class="count">{{ devices.length }}</span></h1>
        <p class="page-lede">連到同一個 GitHub repo 的電腦。每台的設定各存一個檔案，兩台同時修改也不會衝突。</p>
      </div>
    </header>

    <ol class="trunk" aria-label="連到這個 hub 的電腦">
      <li>
        <span class="dot" aria-hidden="true" />
        <div>
          <p class="section-title">{{ state?.remote ? remoteName(state.remote) : "還沒連接 GitHub" }}</p>
          <p class="quiet text-sm">{{ state?.remote ? "GitHub 上的 hub，每台電腦從這裡拉取" : "只有這台電腦，連接後其他電腦才會出現在這裡" }}</p>
        </div>
      </li>
      <li v-for="(d, i) in devices" :key="d.id" :data-here="i === 0 || undefined">
        <span class="dot" aria-hidden="true" />
        <div class="grid gap-2">
          <p class="flex flex-wrap items-center gap-2">
            <span class="section-title">{{ d.name }}</span>
            <Badge v-if="i === 0" color="primary" variant="soft" size="sm">這台</Badge>
            <Badge v-if="state?.auto_update?.device === d.id" color="secondary" variant="outline" size="sm">負責自動更新</Badge>
            <Badge v-if="d.auto_push" color="secondary" variant="outline" size="sm">自動推送</Badge>
          </p>
          <p class="quiet text-sm">{{ OS[d.os] || d.os }} {{ d.arch }}</p>
          <p class="text-sm">
            <template v-if="on(d).length">交給 {{ on(d).map(label).join("、") }}</template>
            <template v-else>沒有開啟任何 agent</template>
          </p>
          <p v-if="d.exclude?.length" class="text-sm text-balsa-warning">這台不用：{{ d.exclude.join("、") }}</p>
        </div>
      </li>
    </ol>
  </section>
</template>
