// The one place that talks to the lss server: state, commands, and the
// feedback (toasts, output log, prompts) every page shares.
import { reactive, ref } from "vue";
import type { ToastItem } from "@/components/ui/ToastViewport.vue";

export interface Skill {
  name: string;
  source: string;
  path?: string;
  ref?: string;
  commit?: string;
  description?: string;
  pinned: boolean;
  targets?: string[];
  excluded: boolean;
  high: number;
  medium: number;
  updated_at?: string;
  update_to?: string;
  orphan?: boolean; // in the hub with no record of its source
}
export interface Target {
  name: string;
  label: string;
  path: string;
  custom: boolean;
  enabled: boolean;
  detected: boolean;
  mode?: string;
}
export interface Device {
  id: string;
  name: string;
  os: string;
  arch?: string;
  auto_push?: boolean;
  exclude?: string[];
  targets?: Record<string, { enabled: boolean }>;
}
export interface State {
  version: string;
  os: string;
  initialized: boolean;
  error?: string;
  device?: Device;
  hub?: string;
  remote?: string;
  ahead: number;
  behind: number;
  pushed: boolean;
  dirty: boolean;
  last_sync?: string;
  schedule: boolean;
  updates_checked?: string;
  auto_update?: { device: string; name: string; every: string; mine: boolean };
  skills: Skill[];
  targets: Target[];
  devices: Device[];
  project?: { root: string; targets: string[]; skills: Skill[] };
  // diff: how the agent folder's copy differs from the hub's (a = agent, b = hub)
  blocked?: { skill: string; agents: string[]; diff?: { changed?: string[]; only_a?: string[]; only_b?: string[] } }[];
  // skill folders in the agents' folders that lss did not put there
  unmanaged?: { skill: string; agents: string[] }[];
}
export interface Finding {
  severity: string;
  text: string;
  file: string;
  line: number;
  rule: string;
}

const TOKEN = location.hash.slice(1);

async function api<T>(path: string, body?: unknown): Promise<T> {
  const res = await fetch(path, {
    method: body ? "POST" : "GET",
    headers: { "X-LSS-Token": TOKEN, "Content-Type": "application/json" },
    body: body ? JSON.stringify(body) : undefined,
  });
  if (!res.ok) throw new Error((await res.text()) || res.statusText);
  return res.json() as Promise<T>;
}

export const OS: Record<string, string> = { darwin: "macOS", windows: "Windows", linux: "Linux" };
export const when = (t: string) =>
  new Date(t).toLocaleString("zh-TW", { hour12: false, month: "numeric", day: "numeric", hour: "2-digit", minute: "2-digit" });
export const short = (c?: string) => (c ? c.slice(0, 7) : "");
// repoOf names where a skill came from the way people say it: owner/repo,
// or the folder name for a local git source.
export const repoOf = (s: Skill) => {
  if (s.orphan) return "來源不明";
  if (s.source === "local") return "自己寫的";
  if (s.source.startsWith("zip:")) return s.source.slice(4);
  if (/^file:/.test(s.source)) return s.source.replace(/\/+$/, "").split("/").pop()!;
  return s.source.replace(/^(https?:\/\/)?github\.com\//, "").replace(/\.git$/, "");
};
// remoteName shortens a hub remote to owner/repo.
export const remoteName = (url?: string) =>
  (url ?? "").replace(/^.*github\.com[:/]/, "").replace(/\.git$/, "").replace(/\/+$/, "").split("/").slice(-2).join("/");
const SHORT: Record<string, string> = {
  claude: "Claude", codex: "Codex", agents: ".agents", gemini: "Gemini", copilot: "Copilot",
  cursor: "Cursor", opencode: "OpenCode", windsurf: "Windsurf", "xcode-claude": "Xcode Claude", "xcode-codex": "Xcode Codex",
};
export const agentShort = (t: Target) => SHORT[t.name] ?? t.label;
// reaches says whether this device puts the skill into the agent's folder.
export const reaches = (s: Skill, t: Target) => !s.excluded && (!s.targets?.length || s.targets.includes(t.name));

// ---- appearance: follow the system, or keep light or dark ----
export type Appearance = "system" | "light" | "dark";
const darkQuery = matchMedia("(prefers-color-scheme: dark)");
export const appearance = ref<Appearance>((localStorage.getItem("lss-appearance") as Appearance) || "system");
export const scheme = ref<"light" | "dark">("light");
export function applyAppearance(a: Appearance = appearance.value) {
  appearance.value = a;
  localStorage.setItem("lss-appearance", a);
  scheme.value = a === "system" ? (darkQuery.matches ? "dark" : "light") : a;
  document.documentElement.dataset.mode = a;
  document.documentElement.dataset.scheme = scheme.value;
}
darkQuery.addEventListener("change", () => applyAppearance());
applyAppearance();

export const state = ref<State | null>(null);
export const offline = ref("");
export const busy = ref<string | null>(null); // label of the running command
export const running = ref<string | null>(null); // its first argument, e.g. "push"
export const checking = ref(false);
export const toasts = ref<readonly ToastItem[]>([]);
export const log = reactive({ open: false, title: "", text: "", ok: true, zh: "" });
export const prompt = reactive({ open: false, title: "", text: "", value: "", ok: "", input: false, resolve: (_: string | null) => {} });

let seq = 0;
export function toast(title: string, color: ToastItem["color"] = "success", description?: string) {
  // warnings stay until read; confirmations go away on their own
  toasts.value = [...toasts.value, { id: `t${++seq}`, title, description, color, variant: "surface", dismissible: true, sticky: color === "warning" }];
}

export async function refresh() {
  try {
    state.value = await api<State>("/api/state");
  } catch (e) {
    offline.value = (e as Error).message;
  }
}

export interface Choice {
  name: string;
  description?: string;
}
// Conflict is a skill two computers changed: the user picks a version.
export interface Version {
  device?: string;
  when?: string;
  removed?: boolean;
}
export interface Conflict {
  skill: string;
  files: string[];
  mine: Version;
  theirs: Version;
  diff?: string; // from GitHub's version (-) to this computer's (+)
}
export interface Report {
  installed?: string[];
  updated?: string[];
  removed?: string[];
  reattached?: string[];
  failed?: { skill: string; why: string; zh?: string; risky?: Finding[] }[];
  synced: boolean;
  no_agents?: boolean;
  latest?: { version: string; newer: boolean };
  installer?: boolean;
  remote?: "moved" | "renamed" | "conflict" | "replaced";
  backup?: string;
  conflicts?: Conflict[];
  deployed?: { agents: string[]; dir: string; skills: string[]; changed?: string[]; skipped?: { skill: string; why: string }[]; error?: string }[];
}
interface RunResult {
  ok: boolean;
  output: string;
  error?: string;
  error_zh?: string;
  choices?: Choice[];
  report?: Report;
}

// Commands whose output is the answer: the log stays open after they finish.
const READS = new Set(["update --check", "doctor", "audit", "status", "sync --dry-run", "list"]);

const agentName = (n: string) => state.value?.targets.find((t) => t.name === n)?.label ?? n;

// deployNotes turns what a sync did into Chinese: where skills arrived and
// where they could not be placed. With installed skills it speaks about them.
function deployNotes(rep: Report): { ok: string; warn: string[] } {
  const r = { ...rep, installed: rep.installed ?? rep.updated };
  if (!r.synced) return { ok: "", warn: [] };
  if (r.no_agents) return { ok: "", warn: ["這台電腦沒有開啟任何 agent，skill 只存進 hub。到 Agents 頁打開要用的工具。"] };
  const warn: string[] = [];
  const got: string[] = [];
  for (const d of r.deployed ?? []) {
    const who = d.agents.map(agentName).join("、");
    if (d.error) warn.push(`${who}：${d.error}`);
    // a folder lss did not put there is shown once on the Skills page, not
    // after every push and pull; only the skills just installed are named here
    for (const sk of d.skipped ?? []) if (r.installed?.includes(sk.skill)) warn.push(`${sk.skill} 沒有放進 ${who}：${sk.why}`);
    const mine = r.installed ? r.installed.filter((n) => d.skills.includes(n) && !d.skipped?.some((x) => x.skill === n)) : d.changed ?? [];
    if (!d.error && mine.length) got.push(who);
  }
  if (r.installed && !got.length && !warn.length) warn.push("這台電腦設定為不使用這些 skill，所以沒有放進任何 agent。");
  return { ok: got.length ? `已同步到 ${got.join("、")}` : "", warn };
}

export interface Outcome {
  ok: boolean;
  choices?: Choice[];
  report?: Report;
  error?: string;
  errorZh?: string;
  notes: { ok: string; warn: string[] };
}

// exec runs one lss command and says how it went, without telling the user:
// callers that show the result themselves (the install dialog) use it.
export async function exec(args: string[], label: string): Promise<Outcome | null> {
  if (busy.value) return null;
  busy.value = label;
  running.value = args[0] === "-p" ? "project" : args[0]!;
  let r: RunResult;
  try {
    r = await api<RunResult>("/api/run", { args });
  } catch (e) {
    r = { ok: false, output: "", error: (e as Error).message };
  }
  busy.value = null;
  running.value = null;
  await refresh();
  const text = (r.output || "").trimEnd() + (r.error ? "\n\n" + r.error : "");
  const ok = !r.error;
  const errorZh = r.error_zh || "lss 回報了錯誤，下面是英文原文。看不懂的話，可以把它複製給我或到 GitHub 開 issue。";
  if (!r.choices?.length) Object.assign(log, { title: (ok ? "" : "沒有完成：") + label, text: text || "沒有輸出。", ok, zh: ok ? "" : errorZh });
  return { ok, choices: r.choices?.length ? r.choices : undefined, report: r.report, error: r.error, errorZh: ok ? undefined : errorZh, notes: deployNotes(r.report ?? { synced: false }) };
}

// run executes one lss command and reports the outcome as a toast or, for
// failures and read-only commands, in the log. It returns the skills to
// choose from when the command needs a choice.
export async function run(args: string[], label: string, done?: string): Promise<Choice[] | null> {
  const o = await exec(args, label);
  if (!o) return null;
  if (o.choices) return o.choices;
  if (offerChoice(o, args, label, done)) return null;
  if (!o.ok || READS.has(args.join(" "))) {
    log.open = true;
    return null;
  }
  toast(done || "完成：" + label, o.notes.warn.length ? "warning" : "success", [o.notes.ok, ...o.notes.warn].filter(Boolean).join("；") || undefined);
  return null;
}

// ---- conflicts ----
// When a push or pull stops because two computers changed the same skill, the
// user picks a version of each and the same command runs again with the choice.
export const clash = reactive({
  open: false,
  list: [] as Conflict[],
  pick: {} as Record<string, "mine" | "theirs">,
  args: [] as string[],
  label: "",
  done: undefined as string | undefined,
});

function offerChoice(o: Outcome, args: string[], label: string, done?: string): boolean {
  const list = o.report?.conflicts;
  if (o.ok || !list?.length) return false;
  // picks made before a newer conflict turned up are kept
  const pick = Object.fromEntries(Object.entries(clash.pick).filter(([n]) => list.some((c) => c.skill === n)));
  Object.assign(clash, { open: true, list, pick, args: args.slice(0, 1), label, done });
  return true;
}

export async function settle() {
  const names = (side: "mine" | "theirs") => clash.list.filter((c) => clash.pick[c.skill] === side).map((c) => c.skill).join(",");
  const args = [...clash.args];
  if (names("mine")) args.push("--keep-mine", names("mine"));
  if (names("theirs")) args.push("--keep-theirs", names("theirs"));
  clash.open = false;
  await run(args, clash.label, clash.done);
  if (!clash.open) clash.pick = {};
}

// ---- work dialog ----
// Installs, updates and removals show their work in one dialog: the steps
// lss reports while it runs, then what changed and where it arrived.

export type Step = "fetch" | "scan" | "hub" | "deploy";
export type WorkKind = "install" | "update" | "remove" | "reattach" | "import";
export const STEPS: Record<WorkKind, { step: Step; label: string }[]> = {
  install: [{ step: "fetch", label: "下載" }, { step: "scan", label: "安全掃描" }, { step: "hub", label: "存進 hub" }, { step: "deploy", label: "放進 agents" }],
  update: [{ step: "fetch", label: "下載新版" }, { step: "scan", label: "安全掃描" }, { step: "hub", label: "存進 hub" }, { step: "deploy", label: "放進 agents" }],
  remove: [{ step: "hub", label: "從 hub 移除" }, { step: "deploy", label: "從 agents 移除" }],
  reattach: [{ step: "fetch", label: "找來源" }, { step: "scan", label: "比對與掃描" }, { step: "hub", label: "記下來源" }, { step: "deploy", label: "放進 agents" }],
  import: [{ step: "scan", label: "安全掃描" }, { step: "hub", label: "存進 hub" }, { step: "deploy", label: "放進 agents" }],
};
export const VERBS: Record<WorkKind, string> = { install: "安裝", update: "更新", remove: "移除", reattach: "接回來源", import: "收進" };
export const work = reactive({
  open: false,
  kind: "install" as WorkKind,
  subject: "", // what is being worked on, in one line
  phase: "working" as "working" | "done" | "partial" | "failed",
  step: "" as Step | "",
  elapsed: 0,
  slow: false, // the source is on the network
  zip: false, // installing from a zip: the first step unpacks it
  args: [] as string[], // the command, to run again with --allow-risky
  outcome: null as Outcome | null,
  pushing: false,
  pushed: "" as "" | "ok" | "failed",
  again: null as null | (() => void), // "install another"
});
// skills that just arrived or changed: the Skills page marks their rows
export const fresh = ref<string[]>([]);

export async function doWork(kind: WorkKind, args: string[], subject: string, opts: { slow?: boolean; zip?: boolean; again?: () => void } = {}): Promise<Outcome | null> {
  if (busy.value) return null;
  Object.assign(work, { open: true, kind, subject, phase: "working", step: "", elapsed: 0, slow: !!opts.slow, zip: !!opts.zip, args, outcome: null, pushing: false, pushed: "", again: opts.again ?? null });
  const tick = window.setInterval(() => work.elapsed++, 1000);
  let polling = true;
  (async () => {
    while (polling) {
      try {
        const p = await api<{ step: Step | "" }>("/api/progress");
        if (polling && p.step) work.step = p.step;
      } catch {
        /* the next poll may work */
      }
      await new Promise((ok) => setTimeout(ok, 250));
    }
  })();
  const verb = VERBS[kind];
  const o = await exec(args, verb + " " + subject);
  polling = false;
  clearInterval(tick);
  if (!o) return (work.open = false), null;
  if (o.choices) {
    work.open = false; // the caller asks which skills
    return o;
  }
  work.outcome = o;
  const names = o.report?.installed ?? o.report?.updated ?? o.report?.reattached ?? [];
  // some skills of a pack went in, some did not
  work.phase = o.ok ? "done" : names.length ? "partial" : "failed";
  if (work.phase !== "failed" && kind !== "remove") fresh.value = names;
  if (!work.open) {
    // sent to the background: say how it went
    if (work.phase === "partial") log.open = true;
    else if (o.ok) toast(`已${verb} ${(names.length ? names : o.report?.removed ?? [subject]).join("、")}`, o.notes.warn.length ? "warning" : "success", [o.notes.ok, ...o.notes.warn].filter(Boolean).join("；") || undefined);
    else log.open = true;
  }
  return o;
}

// installAnyway runs the last install again for skills the audit held
// back, once the user has read what it found.
export function installAnyway(names: string[]) {
  const { kind, args, subject, again } = work;
  if (kind === "reattach") return doWork(kind, [...args, "--allow-risky"], subject, { again: again ?? undefined });
  // import names the skills to take in; the others are already in the hub
  if (kind === "import") return doWork(kind, ["import", ...names, "--allow-risky"], names.join("、"));
  const base: string[] = [];
  for (let i = 0; i < args.length; i++) {
    if (args[i] === "--skill") i++;
    else if (args[i] !== "--all") base.push(args[i]!);
  }
  return doWork("install", [...base, "--skill", names.join(","), "--allow-risky"], names.join("、"), { zip: work.zip, again: again ?? undefined });
}

// uploadZip hands a zip chosen in the browser to lss, which keeps a copy
// to install from (the page cannot know where the file is).
export async function uploadZip(file: File): Promise<string> {
  const res = await fetch("/api/upload?name=" + encodeURIComponent(file.name), {
    method: "POST",
    headers: { "X-LSS-Token": TOKEN, "Content-Type": "application/zip" },
    body: file,
  });
  if (!res.ok) throw new Error((await res.text()) || res.statusText);
  return ((await res.json()) as { path: string }).path;
}
export const isZipSource = (s: Skill) => s.source.startsWith("zip:");

// pushNow shares what was just done with the other devices from the dialog.
export async function pushNow() {
  work.pushing = true;
  const o = await exec(["push"], "推送");
  work.pushing = false;
  work.pushed = o?.ok ? "ok" : "failed";
  if (o && offerChoice(o, ["push"], "推送到 GitHub", "已推送到 GitHub")) work.open = false;
}

// shortSource turns what the user pasted into something readable in one line.
export function shortSource(s: string) {
  s = s.trim().replace(/^https?:\/\/(www\.)?github\.com\//, "").replace(/\.git$/, "").replace(/\/+$/, "");
  if (/^(file:|\/|~|[A-Za-z]:[\\/])/.test(s)) return s.split(/[\\/]/).filter(Boolean).slice(-2).join("/");
  return s;
}

export function showLog() {
  if (log.text) log.open = true;
}

// ask opens the shared prompt; it resolves to the typed value (or "" for a
// plain confirmation) and to null when cancelled.
export function ask(title: string, text: string, ok: string, value: string | null = null): Promise<string | null> {
  return new Promise((resolve) => {
    Object.assign(prompt, { open: true, title, text, ok, value: value ?? "", input: value !== null, resolve });
  });
}

// checkUpdates looks for newer versions in the background when the last
// check is older than six hours; it never blocks other commands.
export async function checkUpdates(force = false) {
  const st = state.value;
  if (!st?.initialized || checking.value || !st.skills.some((s) => s.source !== "local" && !isZipSource(s) && !s.pinned)) return;
  const age = st.updates_checked ? Date.now() - new Date(st.updates_checked).getTime() : Infinity;
  if (!force && age < 6 * 3600e3) return;
  checking.value = true;
  try {
    await api("/api/run", { args: ["update", "--check"] });
  } catch {
    /* a failed background check is retried next time */
  }
  checking.value = false;
  await refresh();
}

// release is the newest lss on GitHub when it is newer than this one;
// done says what happened after the user pressed 更新.
export const release = ref<{ version: string; done?: "restart" | "installer" | "restarting" | "manual" } | null>(null);
const SKIP = "lss-skip-release";

// checkRelease asks GitHub once per page load whether a newer lss exists.
export async function checkRelease() {
  try {
    const r = await api<RunResult>("/api/run", { args: ["self-update", "--check"] });
    const v = r.report?.latest;
    if (v?.newer && localStorage.getItem(SKIP) !== v.version) release.value = { version: v.version };
  } catch {
    /* offline: say nothing */
  }
}

export function skipRelease() {
  if (release.value) localStorage.setItem(SKIP, release.value.version);
  release.value = null;
}

// updateSelf replaces the lss program. The running interface stays on the
// old version until lss is started again, so the banner says so.
export async function updateSelf() {
  const v = release.value;
  if (!v || busy.value) return;
  busy.value = `更新 lss 到 ${v.version}`;
  let r: RunResult;
  try {
    r = await api<RunResult>("/api/run", { args: ["self-update"] });
  } catch (e) {
    r = { ok: false, output: "", error: (e as Error).message };
  }
  busy.value = null;
  if (r.ok) {
    if (r.report?.installer) {
      release.value = { version: v.version, done: "installer" };
      waitForInstaller(v.version);
    } else {
      release.value = { version: v.version, done: "restarting" };
      await restartUI();
    }
    return;
  }
  Object.assign(log, {
    open: true,
    title: "沒有完成：更新 lss",
    text: ((r.output || "").trimEnd() + "\n\n" + (r.error ?? "")).trim(),
    ok: false,
    zh: r.error_zh || "更新失敗，原本的 lss 沒有變動。可以改用 GitHub Releases 頁的安裝檔重裝新版。",
  });
}

const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms));

// restartUI has the server start the program on disk (the new version) in
// its place, on the same address and token, then reloads the page.
export async function restartUI() {
  const v = release.value?.version;
  let before = 0;
  try {
    before = (await api<{ pid: number }>("/api/ping")).pid;
    const r = await api<{ ok: boolean; error?: string }>("/api/restart", {});
    if (!r.ok) throw new Error(r.error);
  } catch {
    if (v) release.value = { version: v, done: "manual" };
    return;
  }
  for (let i = 0; i < 60; i++) {
    await sleep(500);
    try {
      const p = await api<{ pid: number }>("/api/ping");
      if (p.pid !== before) {
        location.reload();
        return;
      }
    } catch {
      /* still starting */
    }
  }
  if (v) release.value = { version: v, done: "manual" };
}

// waitForInstaller watches for the macOS installer to put the new program in
// place, then restarts onto it.
async function waitForInstaller(version: string) {
  for (let i = 0; i < 600; i++) {
    await sleep(3000);
    if (release.value?.done !== "installer") return;
    try {
      const d = await api<{ running: string; disk: string }>("/api/disk-version");
      if (d.disk && d.disk !== d.running) {
        release.value = { version, done: "restarting" };
        await restartUI();
        return;
      }
    } catch {
      /* try again */
    }
  }
}

// quitUI stops lss (it runs without a terminal window to close).
export const quitted = ref(false);
export async function quitUI() {
  try {
    await api("/api/quit", {});
  } catch {
    /* already gone */
  }
  quitted.value = true;
}

const docs = new Map<string, { content: string; findings: Finding[] | null }>();
// skillDoc returns SKILL.md and its audit findings; cached so reopening a
// skill shows it at once while a fresh copy loads.
export function cachedDoc(name: string) {
  return docs.get(name);
}
export async function skillDoc(name: string) {
  const r = await api<{ content: string; findings: Finding[] | null }>(`/api/skill?name=${encodeURIComponent(name)}&project=0`);
  docs.set(name, r);
  return r;
}
