<script setup lang="ts">
// Two computers changed the same skill: show both versions and let the user
// pick one for each, then run the push or pull again with that choice.
import { computed } from "vue";
import { Check, Cloud, Laptop } from "@lucide/vue";
import Modal from "@/components/ui/Modal.vue";
import Button from "@/components/ui/Button.vue";
import CodeBlock from "@/components/ui/CodeBlock.vue";
import { busy, clash, settle, showLog, when, type Version } from "@/lss";

const left = computed(() => clash.list.filter((c) => !clash.pick[c.skill]).length);
const verb = computed(() => (clash.args[0] === "pull" ? "拉取" : "推送"));

function about(v: Version) {
  const who = [v.device, v.when && when(v.when)].filter(Boolean).join("，");
  return v.removed ? `已移除${who ? `（${who}）` : ""}` : who || "沒有修改紀錄";
}
function log() {
  clash.open = false;
  showLog();
}
</script>

<template>
  <Modal id="clash" v-model="clash.open" size="lg" variant="surface" close-label="先不處理" title="要留哪一份？"
    description="兩台電腦改了同一個 skill。選好之前，這台的 hub 不會變動；沒選的那份會留在 git 紀錄裡。">
    <ul class="clash">
      <li v-for="c in clash.list" :key="c.skill">
        <h3 :id="`clash-${c.skill}`">{{ c.skill }}</h3>
        <div class="clash-sides" role="group" :aria-labelledby="`clash-${c.skill}`">
          <div>
            <Button class="w-full" size="sm" :variant="clash.pick[c.skill] === 'mine' ? 'solid' : 'outline'" :color="clash.pick[c.skill] === 'mine' ? 'primary' : 'neutral'"
              :prefix-icon="clash.pick[c.skill] === 'mine' ? Check : Laptop" :aria-pressed="clash.pick[c.skill] === 'mine'" @click="clash.pick[c.skill] = 'mine'">用這台的</Button>
            <p>{{ about(c.mine) }}</p>
          </div>
          <div>
            <Button class="w-full" size="sm" :variant="clash.pick[c.skill] === 'theirs' ? 'solid' : 'outline'" :color="clash.pick[c.skill] === 'theirs' ? 'primary' : 'neutral'"
              :prefix-icon="clash.pick[c.skill] === 'theirs' ? Check : Cloud" :aria-pressed="clash.pick[c.skill] === 'theirs'" @click="clash.pick[c.skill] = 'theirs'">用 GitHub 的</Button>
            <p>{{ about(c.theirs) }}</p>
          </div>
        </div>
        <details v-if="c.diff">
          <summary>看兩份差在哪裡</summary>
          <CodeBlock :code="c.diff" label="− GitHub 的　＋ 這台的" language="text" wrap :collapsed-lines="24" />
        </details>
      </li>
    </ul>
    <template #footer>
      <Button variant="outline" color="neutral" @click="log">完整訊息</Button>
      <Button :disabled="!!left || !!busy" @click="settle">{{ left ? `還有 ${left} 個沒選` : `套用並${verb}` }}</Button>
    </template>
  </Modal>
</template>
