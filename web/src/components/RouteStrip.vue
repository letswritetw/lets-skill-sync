<script setup lang="ts">
// The route: this computer, the GitHub repo and the other computers on one
// line, with what is waiting to travel between them and the one action that
// moves it. While a push or pull runs, the line shows the direction.
import { computed } from "vue";
import { ArrowDownToLine, ArrowUpFromLine } from "@lucide/vue";
import Button from "@/components/ui/Button.vue";
import { OS, busy, remoteName, run, running, state, when } from "@/lss";

const st = computed(() => state.value!);
const others = computed(() => st.value.devices.filter((d) => d.id !== st.value.device?.id));

const push = { label: "推送", icon: ArrowUpFromLine, args: ["push"], what: "推送到 GitHub", done: "已推送到 GitHub" };
const pull = { label: "拉取", icon: ArrowDownToLine, args: ["pull"], what: "從 GitHub 拉取", done: "已從 GitHub 拉取並部署" };

// one sentence for where things stand, and what resolves it
const v = computed(() => {
  const s = st.value;
  if (busy.value) return { title: busy.value + "…", text: "完成後會通知你。", acts: [] };
  if (!s.remote) return { title: "只存在這台電腦", text: "連接 GitHub 之後，其他電腦才拿得到這些 skills。在終端機執行 lss init --repo <網址>。", acts: [] };
  if (!s.pushed) return { title: "還沒推送過", text: "推送之後，其他電腦就能拉取。", acts: [push] };
  if (s.behind) return { title: `GitHub 上有 ${s.behind} 項新變更`, text: "來自其他電腦。拉取後會部署到這台的 agents。", acts: s.ahead || s.dirty ? [pull, push] : [pull] };
  if (s.ahead || s.dirty) return { title: s.ahead ? `${s.ahead} 項變更還沒推送` : "有變更還沒推送", text: "推送之後，其他電腦下次拉取就會跟上。", acts: [push, pull] };
  return { title: "每台電腦都一樣", text: s.last_sync ? `上次部署在 ${when(s.last_sync)}。` : "和 GitHub 一致。", acts: [pull] };
});

// what the leg between this computer and GitHub carries
const leg = computed(() => {
  const s = st.value;
  if (running.value === "push") return { flow: "out", label: "推送中" };
  if (running.value === "pull") return { flow: "in", label: "拉取中" };
  if (!s.remote) return { flow: "none", label: "" };
  if (s.behind) return { flow: "wait-in", label: `${s.behind} 項新變更` };
  if (s.ahead || s.dirty || !s.pushed) return { flow: "wait-out", label: s.ahead ? `${s.ahead} 項待推送` : "有變更待推送" };
  return { flow: "still", label: "" };
});
</script>

<template>
  <section class="route" aria-labelledby="route-title">
    <div class="route-head">
      <div aria-live="polite">
        <h2 id="route-title" class="route-title">{{ v.title }}</h2>
        <p class="route-text">{{ v.text }}</p>
      </div>
      <div v-if="v.acts.length" class="route-acts">
        <Button v-for="(a, i) in v.acts" :key="a.label" :variant="i ? 'outline' : 'solid'" :color="i ? 'neutral' : 'primary'"
          size="sm" :prefix-icon="a.icon" :disabled="!!busy" @click="run(a.args, a.what, a.done)">{{ a.label }}</Button>
      </div>
    </div>

    <ol class="route-line" :data-flow="leg.flow" :data-remote="st.remote ? 'yes' : 'no'">
      <li class="station" data-kind="here">
        <span class="dot" aria-hidden="true" />
        <span class="station-name">{{ st.device?.name }}</span>
        <span class="station-note">這台 {{ OS[st.os] || st.os }}</span>
      </li>
      <li class="leg" :aria-label="leg.label || undefined">
        <span v-if="leg.label" class="leg-label">{{ leg.label }}</span>
      </li>
      <li class="station" data-kind="hub">
        <span class="dot" aria-hidden="true" />
        <span class="station-name">{{ st.remote ? remoteName(st.remote) : "GitHub" }}</span>
        <span class="station-note">{{ st.remote ? "GitHub" : "尚未連接" }}</span>
      </li>
      <li class="leg leg-far" aria-hidden="true" />
      <li class="station station-far" data-kind="others">
        <span class="dot" aria-hidden="true" />
        <span class="station-name">{{ others.length ? others.map((d) => d.name).join("、") : "其他電腦" }}</span>
        <span class="station-note">{{ others.length ? `${others.length} 台其他電腦` : "還沒有，用同一個 repo 連上來" }}</span>
      </li>
    </ol>
  </section>
</template>
