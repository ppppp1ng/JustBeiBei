<script lang="ts" setup>
import { computed, nextTick, onMounted, onUnmounted, ref } from 'vue'
import {
  CheckSpelling,
  ExportProgress,
  GetAttribution,
  GetBooks,
  GetMonthlyActivity,
  GetSettings,
  GetWeeklyActivity,
  ImportProgress,
  DownloadImportTemplate,
  ImportWordBook,
  PrepareWordAudio,
  SaveSettings,
  StartLearn,
  StartReview,
  SubmitResult,
} from '../wailsjs/go/main/App'

type BookInfo = { id: string; title: string; total: number; learned: number; due: number; new: number; builtin: boolean }
type Word = {
  word: string; ipa: string; definition: string; cet6: boolean
  is_derivative: boolean; parent: string; aliases: string[]
}
type Question = {
  kind: string
  word: string; ipa: string; definition: string
  options: string[]; answer: string
  timeLimitSec: number; aliases: string[]; cet6: boolean
}
type Session = { mode: string; bookId: string; bookTitle: string; words: Word[]; questions: Question[] }
type Settings = { groupSize: number; activeBook: string }
type Attribution = { forms: string; definitions: string; license: string; note: string; audio: string }
type WordStep = { word: Word; questions: Question[] }
type DayActivity = { day: string; learn: number; review: number }
type MonthActivity = { year: number; month: number; days: DayActivity[] }
type CalCell = { key: string; date?: number; act?: DayActivity; isToday?: boolean; title?: string }
type View = 'home' | 'study' | 'data' | 'settings' | 'session'

const weekNames = ['日', '一', '二', '三', '四', '五', '六']
const coverPalettes = [
  { bg: '#9a2b2b', fg: '#fff8f0', mute: 'rgba(255,248,240,0.72)' },
  { bg: '#6d3a2e', fg: '#f8f1e8', mute: 'rgba(248,241,232,0.72)' },
  { bg: '#3e3a4a', fg: '#f4f0ea', mute: 'rgba(244,240,234,0.72)' },
  { bg: '#2f4a45', fg: '#f3f6f2', mute: 'rgba(243,246,242,0.72)' },
  { bg: '#7a3e1d', fg: '#fff5ea', mute: 'rgba(255,245,234,0.72)' },
  { bg: '#4a3050', fg: '#f8f0f6', mute: 'rgba(248,240,246,0.72)' },
  { bg: '#1f4a5c', fg: '#eef6f8', mute: 'rgba(238,246,248,0.72)' },
  { bg: '#5c3d2e', fg: '#f7f0e8', mute: 'rgba(247,240,232,0.72)' },
]

const view = ref<View>('home')
const books = ref<BookInfo[]>([])
const settings = ref<Settings>({ groupSize: 15, activeBook: '' })
const attr = ref<Attribution>({ forms: '', definitions: '', license: '', note: '', audio: '' })
const weekly = ref<DayActivity[]>([])
const monthly = ref<MonthActivity | null>(null)
const toast = ref('')
const busy = ref(false)
const leaveAsk = ref(false)

const session = ref<Session | null>(null)
const steps = ref<WordStep[]>([])
const wordIndex = ref(0)
const phase = ref<'card' | 'quiz' | 'done'>('card')
const revealed = ref(false)
const qIndex = ref(0)
const chosen = ref<string | null>(null)
const spellInput = ref('')
const spellLeft = ref(30)
const lastCorrect = ref<boolean | null>(null)
const scored = ref(0)
const wrongs = ref(0)
let timer: number | null = null

const currentBook = computed(() => books.value.find(b => b.id === settings.value.activeBook) ?? books.value[0] ?? null)
const stackedBooks = computed(() => books.value.filter(b => b.id !== currentBook.value?.id))

const currentStep = computed(() => steps.value[wordIndex.value] ?? null)
const currentQ = computed(() => currentStep.value?.questions[qIndex.value] ?? null)
const totalWords = computed(() => steps.value.length)

const weekMax = computed(() => Math.max(1, ...weekly.value.flatMap(d => [d.learn, d.review])))
const monthMax = computed(() => Math.max(1, ...(monthly.value?.days ?? []).flatMap(d => [d.learn, d.review])))

const calendarCells = computed<CalCell[]>(() => {
  const m = monthly.value
  if (!m) return []
  const firstWeekday = new Date(m.year, m.month - 1, 1).getDay()
  const leading = (firstWeekday + 6) % 7
  const cells: CalCell[] = []
  for (let i = 0; i < leading; i++) cells.push({ key: `pad-l-${i}` })
  const today = localDay(new Date())
  for (const d of m.days) {
    cells.push({
      key: d.day,
      date: Number(d.day.slice(8, 10)),
      act: d,
      isToday: d.day === today,
      title: `${d.day}  学习 ${d.learn} · 复习 ${d.review}`,
    })
  }
  while (cells.length % 7 !== 0) cells.push({ key: `pad-t-${cells.length}` })
  return cells
})

function hashId(id: string): number {
  let h = 0
  for (let i = 0; i < id.length; i++) h = (h * 33 + id.charCodeAt(i)) >>> 0
  return h
}
function coverPalette(id: string) {
  return coverPalettes[hashId(id) % coverPalettes.length]
}
function coverStyle(b: BookInfo) {
  const p = coverPalette(b.id)
  return { background: p.bg, color: p.fg }
}
function coverMark(title: string) {
  const t = title.trim()
  return t ? t[0] : '词'
}

function localDay(d: Date): string {
  const y = d.getFullYear()
  const m = String(d.getMonth() + 1).padStart(2, '0')
  const day = String(d.getDate()).padStart(2, '0')
  return `${y}-${m}-${day}`
}

function weekdayLabel(day: string): string {
  return `周${weekNames[new Date(`${day}T00:00:00`).getDay()]}`
}

function barHeight(n: number): string {
  return `${Math.round((n / weekMax.value) * 100)}%`
}

function halfStyle(n: number, rgb: string) {
  if (n <= 0) return { backgroundColor: '#f4f0e8' }
  return { backgroundColor: `rgba(${rgb}, ${(0.16 + 0.74 * n / monthMax.value).toFixed(2)})` }
}
function learnStyle(n: number) { return halfStyle(n, '198, 40, 40') }
function reviewStyle(n: number) { return halfStyle(n, '191, 122, 26') }

let cachedVoices: SpeechSynthesisVoice[] = []
let uttered: SpeechSynthesisUtterance | null = null
let speechWarned = false

function refreshVoices() {
  try {
    cachedVoices = window.speechSynthesis?.getVoices() ?? []
  } catch {
    cachedVoices = []
  }
}

function pickVoice(lang: 'en' | 'zh'): SpeechSynthesisVoice | undefined {
  if (!cachedVoices.length) refreshVoices()
  const prefixes = lang === 'zh'
    ? ['zh-cn', 'zh-hans', 'zh', 'zh-tw', 'zh-hk']
    : ['en-us', 'en-gb', 'en-au', 'en']
  const norm = (v: string) => v.replace(/_/g, '-').toLowerCase()
  const matched: SpeechSynthesisVoice[] = []
  for (const p of prefixes) {
    for (const v of cachedVoices) {
      const code = norm(v.lang)
      if (code === p || code.startsWith(p + '-') || (p.length === 2 && code.startsWith(p))) {
        if (!matched.includes(v)) matched.push(v)
      }
    }
    if (matched.length) break
  }
  matched.sort((a, b) => Number(b.localService) - Number(a.localService))
  return matched[0]
}

let recPlayer: HTMLAudioElement | null = null
let playGen = 0

function stopRecording() {
  if (recPlayer) {
    try {
      recPlayer.pause()
      recPlayer.removeAttribute('src')
      recPlayer.load()
    } catch { /* ignore */ }
    recPlayer = null
  }
}

function stopSpeech() {
  playGen += 1
  stopRecording()
  try { window.speechSynthesis?.cancel() } catch { /* ignore */ }
  uttered = null
}

async function speakEnglishWord(word: string) {
  const t = word.trim()
  if (!t) return
  const gen = ++playGen
  stopRecording()
  try { window.speechSynthesis?.cancel() } catch { /* ignore */ }
  try {
    const hit = await Promise.race([
      PrepareWordAudio(t),
      new Promise<null>((resolve) => window.setTimeout(() => resolve(null), 4000)),
    ])
    if (gen !== playGen) return
    if (hit && hit.available && hit.url) {
      const audio = new Audio(hit.url)
      recPlayer = audio
      audio.onerror = () => {
        if (gen === playGen) speak(t, 'en')
      }
      try {
        await audio.play()
        return
      } catch {
        // fall through to TTS
      }
    }
  } catch {
    // fall through to TTS
  }
  if (gen === playGen) speak(t, 'en')
}

function speak(text: string, lang: 'en' | 'zh') {
  const t = text.trim()
  if (!t) return
  const synth = window.speechSynthesis
  if (!synth) {
    if (!speechWarned) {
      speechWarned = true
      showToast('此设备暂不支持语音朗读')
    }
    return
  }
  try {
    synth.cancel()
    const u = new SpeechSynthesisUtterance(t)
    u.lang = lang === 'zh' ? 'zh-CN' : 'en-US'
    u.rate = 0.95
    const voice = pickVoice(lang)
    if (voice) u.voice = voice
    uttered = u
    window.setTimeout(() => {
      try { synth.speak(u) } catch { /* ignore */ }
    }, 40)
  } catch {
    // never crash if a voice is missing
  }
}

function speakCurrent() {
  if (phase.value === 'card' && currentStep.value) {
    void speakEnglishWord(currentStep.value.word.word)
    return
  }
  const q = currentQ.value
  if (phase.value !== 'quiz' || !q) return
  if (q.kind === 'zh2en') speak(q.definition, 'zh')
  else if (q.kind === 'en2zh') void speakEnglishWord(q.word)
  else if (q.kind === 'spell') {
    if (lastCorrect.value === true) void speakEnglishWord(q.word)
    else speak(q.definition, 'zh')
  }
}

function canSpeakCurrent(): boolean {
  if (phase.value === 'card') return !!(currentStep.value?.word.word)
  const q = currentQ.value
  if (phase.value !== 'quiz' || !q) return false
  if (q.kind === 'zh2en') return !!q.definition.trim()
  if (q.kind === 'en2zh') return !!q.word.trim()
  if (q.kind === 'spell') return lastCorrect.value === true ? !!q.word.trim() : !!q.definition.trim()
  return false
}

function showToast(msg: string) {
  toast.value = msg
  window.setTimeout(() => { if (toast.value === msg) toast.value = '' }, 2800)
}

async function loadActivity(bookId?: string) {
  const id = bookId || currentBook.value?.id || settings.value.activeBook || ''
  weekly.value = await GetWeeklyActivity(id)
  monthly.value = await GetMonthlyActivity(id)
}

async function refresh() {
  books.value = await GetBooks()
  settings.value = await GetSettings()
  attr.value = await GetAttribution()
  await loadActivity()
}

function openView(next: Exclude<View, 'session'>) {
  view.value = next
  if (next === 'data') void loadActivity()
}

function buildSteps(s: Session): WordStep[] {
  const map = new Map<string, WordStep>()
  const order: WordStep[] = []
  for (const w of s.words) {
    const st: WordStep = { word: w, questions: [] }
    order.push(st)
    map.set(w.word, st)
  }
  for (const q of s.questions) {
    let st = map.get(q.word)
    if (!st) {
      st = {
        word: { word: q.word, ipa: q.ipa, definition: q.definition, cet6: q.cet6, is_derivative: false, parent: '', aliases: q.aliases || [] },
        questions: [],
      }
      order.push(st)
      map.set(q.word, st)
    }
    st.questions.push(q)
  }
  return order
}

async function start(mode: 'learn' | 'review') {
  const id = currentBook.value?.id
  if (!id) {
    showToast('请先在学习设置里选择一本词书')
    return
  }
  busy.value = true
  try {
    const s = mode === 'learn' ? await StartLearn(id) : await StartReview(id)
    session.value = s
    steps.value = buildSteps(s)
    wordIndex.value = 0
    phase.value = 'card'
    revealed.value = false
    qIndex.value = 0
    chosen.value = null
    spellInput.value = ''
    lastCorrect.value = null
    scored.value = 0
    wrongs.value = 0
    leaveAsk.value = false
    view.value = 'session'
    void nextTick(() => speakEnglishWord(steps.value[0]?.word.word ?? ''))
  } catch (e: any) {
    showToast(String(e?.message || e || '无法开始'))
  } finally {
    busy.value = false
  }
}

function revealCard() {
  revealed.value = true
}

function startWordQuiz() {
  const st = currentStep.value
  if (!st || st.questions.length === 0) {
    nextWord()
    return
  }
  phase.value = 'quiz'
  qIndex.value = 0
  setupQuestion()
}

function nextWord() {
  clearTimer()
  if (wordIndex.value + 1 >= steps.value.length) {
    stopSpeech()
    phase.value = 'done'
    void refresh()
    return
  }
  wordIndex.value += 1
  phase.value = 'card'
  revealed.value = false
  qIndex.value = 0
  chosen.value = null
  lastCorrect.value = null
  spellInput.value = ''
  void nextTick(() => speakEnglishWord(steps.value[wordIndex.value]?.word.word ?? ''))
}

function setupQuestion() {
  chosen.value = null
  lastCorrect.value = null
  spellInput.value = ''
  clearTimer()
  const q = currentQ.value
  if (q?.kind === 'spell') {
    spellLeft.value = q.timeLimitSec || 30
    timer = window.setInterval(() => {
      spellLeft.value -= 1
      if (spellLeft.value <= 0) {
        clearTimer()
        void answerSpell()
      }
    }, 1000)
    window.setTimeout(() => (document.getElementById('spell-input') as HTMLInputElement | null)?.focus(), 30)
    if (q.definition) void nextTick(() => speak(q.definition, 'zh'))
  } else if (q?.kind === 'zh2en') {
    void nextTick(() => speak(q.definition, 'zh'))
  } else if (q?.kind === 'en2zh') {
    void nextTick(() => speakEnglishWord(q.word))
  }
}

function clearTimer() {
  if (timer != null) {
    clearInterval(timer)
    timer = null
  }
}

async function answerMCQ(opt: string) {
  const q = currentQ.value
  const s = session.value
  if (!q || !s || chosen.value !== null) return
  const ok = opt === q.answer
  chosen.value = opt
  lastCorrect.value = ok
  if (ok) scored.value += 1
  else wrongs.value += 1
  await SubmitResult(s.bookId, q.word, q.kind, ok)
}

async function answerSpell() {
  const q = currentQ.value
  const s = session.value
  if (!q || !s || lastCorrect.value !== null) return
  clearTimer()
  const ok = await CheckSpelling(s.bookId, q.word, spellInput.value)
  lastCorrect.value = ok
  if (ok) scored.value += 1
  else wrongs.value += 1
  await SubmitResult(s.bookId, q.word, 'spell', ok)
  if (ok) void speakEnglishWord(q.word)
}

function nextQ() {
  const st = currentStep.value
  if (!st) return
  if (qIndex.value + 1 >= st.questions.length) {
    nextWord()
    return
  }
  qIndex.value += 1
  setupQuestion()
}

async function goHome() {
  clearTimer()
  stopSpeech()
  leaveAsk.value = false
  view.value = 'home'
  session.value = null
  await refresh()
}

function requestLeave() {
  if (phase.value === 'done') {
    void goHome()
    return
  }
  leaveAsk.value = true
}

async function saveSettings(patch: Partial<Settings>) {
  settings.value = await SaveSettings({ ...settings.value, ...patch })
}

async function saveGroup(n: number) {
  await saveSettings({ groupSize: n })
  showToast(`每组 ${n} 个词`)
}

async function chooseBook(id: string) {
  if (!id || id === currentBook.value?.id) return
  settings.value = await SaveSettings({ ...settings.value, activeBook: id })
  books.value = await GetBooks()
  await loadActivity(id)
  showToast(`已切换到「${currentBook.value?.title ?? ''}」`)
}

async function downloadTemplate() {
  if (busy.value) return
  busy.value = true
  try {
    showToast(await DownloadImportTemplate())
  } catch (e: any) {
    showToast(String(e?.message || e || '模板保存失败'))
  } finally {
    busy.value = false
  }
}

async function importBook() {
  if (busy.value) return
  busy.value = true
  try {
    const msg = await ImportWordBook()
    await refresh()
    showToast(msg)
  } catch (e: any) {
    showToast(String(e?.message || e || '导入失败'))
  } finally {
    busy.value = false
  }
}

async function doExport() {
  try { showToast(await ExportProgress()) } catch (e: any) { showToast(String(e?.message || e)) }
}
async function doImport() {
  try {
    showToast(await ImportProgress())
    await refresh()
  } catch (e: any) { showToast(String(e?.message || e)) }
}

function onKey(e: KeyboardEvent) {
  if (e.key === 'Escape') {
    if (leaveAsk.value) { leaveAsk.value = false; return }
    if (view.value === 'session') { requestLeave(); e.preventDefault(); return }
    if (view.value !== 'home') { void goHome(); e.preventDefault() }
    return
  }
  if (view.value !== 'session') return
  if (phase.value === 'card') {
    if (e.key === ' ' || e.key === 'Enter') {
      e.preventDefault()
      if (!revealed.value) revealCard()
      else startWordQuiz()
    }
    return
  }
  if (phase.value !== 'quiz') return
  const q = currentQ.value
  if (!q) return
  if (lastCorrect.value !== null) {
    if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); nextQ() }
    return
  }
  if (q.kind === 'spell') {
    if (e.key === 'Enter') { e.preventDefault(); void answerSpell() }
    return
  }
  const map: Record<string, number> = { '1': 0, '2': 1, '3': 2, '4': 3, a: 0, b: 1, c: 2, d: 3, A: 0, B: 1, C: 2, D: 3 }
  if (map[e.key] != null && q.options[map[e.key]]) {
    e.preventDefault()
    void answerMCQ(q.options[map[e.key]])
  }
}

onMounted(() => {
  void refresh()
  window.addEventListener('keydown', onKey)
  refreshVoices()
  try { window.speechSynthesis?.addEventListener('voiceschanged', refreshVoices) } catch { /* ignore */ }
})
onUnmounted(() => {
  window.removeEventListener('keydown', onKey)
  try { window.speechSynthesis?.removeEventListener('voiceschanged', refreshVoices) } catch { /* ignore */ }
  stopSpeech()
  clearTimer()
})
</script>

<template>
  <div class="shell">
    <template v-if="view!=='session'">
      <header class="top">
        <button v-if="view!=='home'" type="button" class="back" aria-label="返回首页" @click="goHome">
          <span class="back-icon" aria-hidden="true">←</span>
          <span class="back-text">返回</span>
        </button>
        <button class="brand" type="button" @click="goHome">JUST Bei Bei</button>
      </header>

      <main>
        <section v-if="view==='home'" class="home">
          <div class="modules">
            <button class="module learn" type="button" :disabled="busy || !currentBook || currentBook.new===0" @click="start('learn')">
              <span class="label">学习</span>
              <span class="num">{{ currentBook?.new ?? 0 }}</span>
              <span class="hint">个新词等着你</span>
              <span class="caption">当前词书：{{ currentBook?.title ?? '—' }}</span>
            </button>
            <button class="module review" type="button" :disabled="busy || !currentBook || currentBook.due===0" @click="start('review')">
              <span class="label">复习</span>
              <span class="num">{{ currentBook?.due ?? 0 }}</span>
              <span class="hint">个词到了复习时间</span>
              <span class="caption">当前词书：{{ currentBook?.title ?? '—' }}</span>
            </button>
          </div>
        </section>

        <section v-else-if="view==='study'" class="page">
          <h2>学习设置</h2>
          <h3>词书</h3>
          <div class="stack-frame">
            <div class="stack" v-if="currentBook">
              <button class="cover front" type="button" :style="coverStyle(currentBook)" :title="currentBook.title">
                <span class="cover-mark">{{ coverMark(currentBook.title) }}</span>
                <span class="cover-badge">{{ currentBook.builtin ? '内置' : '导入' }}</span>
                <span class="cover-title">{{ currentBook.title }}</span>
                <span class="cover-meta">{{ currentBook.total }} 词</span>
              </button>
              <button
                v-for="b in stackedBooks" :key="b.id"
                class="cover sliver" type="button"
                :style="coverStyle(b)"
                :title="'切换到 ' + b.title"
                @click="chooseBook(b.id)"
              >
                <span class="sliver-title">{{ b.title }}</span>
              </button>
            </div>
            <p v-else class="muted">还没有词书。</p>
            <div class="stack-actions">
              <p class="template-hint">JSON 用 name 作为词书名；CSV 用文件名；音标可空。</p>
              <div class="stack-actions-row">
                <button class="template-btn" type="button" :disabled="busy" @click="downloadTemplate">下载导入模板</button>
                <button class="add-book" type="button" :disabled="busy" @click="importBook">添加词书</button>
              </div>
            </div>
          </div>
          <h3>每组词数</h3>
          <div class="actions">
            <button v-for="n in [10,15,20]" :key="n" type="button" :class="{ primary: settings.groupSize===n }" @click="saveGroup(n)">{{ n }} 个</button>
          </div>
          <p class="muted note">点选旁边露出的封面即可换书。首页的学习、复习和学习数据都会跟着当前翻到前面的这本词书走。</p>
        </section>

        <section v-else-if="view==='data'" class="page">
          <div class="page-head">
            <h2>学习数据</h2>
            <button type="button" class="ghost" @click="refresh">刷新</button>
          </div>

          <h3>词书概览<span v-if="currentBook" class="month-label">{{ currentBook.title }}</span></h3>
          <div class="data-grid single">
            <article v-if="currentBook">
              <h4>{{ currentBook.title }}</h4>
              <div class="stat-row"><span>新词</span><strong>{{ currentBook.new }}</strong></div>
              <div class="stat-row"><span>待复习</span><strong>{{ currentBook.due }}</strong></div>
              <div class="stat-row"><span>已学</span><strong>{{ currentBook.learned }}</strong></div>
              <div class="stat-row"><span>共计</span><strong>{{ currentBook.total }}</strong></div>
            </article>
            <p v-else class="muted">请先在学习设置里选择一本词书。</p>
          </div>

          <h3>近七天</h3>
          <div class="week-chart">
            <div class="legend">
              <span><i class="swatch learn"></i>学习</span>
              <span><i class="swatch review"></i>复习</span>
            </div>
            <div class="week-bars">
              <div v-for="d in weekly" :key="d.day" class="day-col">
                <div class="week-half up">
                  <div v-if="d.learn>0" class="bar learn" :style="{ height: barHeight(d.learn) }"></div>
                </div>
                <div class="baseline"></div>
                <div class="week-half down">
                  <div v-if="d.review>0" class="bar review" :style="{ height: barHeight(d.review) }"></div>
                </div>
                <div class="day-label">{{ weekdayLabel(d.day) }}</div>
              </div>
            </div>
          </div>

          <h3>本月<span v-if="monthly" class="month-label">{{ monthly.year }}年{{ monthly.month }}月</span></h3>
          <div class="calendar">
            <div class="cal-head"><span v-for="w in weekNames.slice(1).concat(weekNames[0])" :key="w">{{ w }}</span></div>
            <div class="cal-grid">
              <div
                v-for="cell in calendarCells" :key="cell.key"
                class="cal-cell" :class="{ empty: cell.date===undefined, today: cell.isToday }"
                :title="cell.title"
              >
                <template v-if="cell.date!==undefined">
                  <span class="day-num">{{ cell.date }}</span>
                  <div class="half" :style="learnStyle(cell.act?.learn ?? 0)"></div>
                  <div class="half" :style="reviewStyle(cell.act?.review ?? 0)"></div>
                </template>
              </div>
            </div>
            <p class="cal-note">上半格为学习，下半格为复习；颜色越深表示数量越多。</p>
          </div>
        </section>

        <section v-else class="page">
          <h2>设置</h2>
          <h3>进度</h3>
          <div class="actions">
            <button type="button" @click="doExport">导出进度</button>
            <button type="button" @click="doImport">导入进度</button>
          </div>
          <h3>来源与许可</h3>
          <p class="muted">{{ attr.forms }}</p>
          <p class="muted">{{ attr.definitions }}</p>
          <p class="muted">{{ attr.license }}</p>
          <p class="muted">{{ attr.audio }}</p>
          <p class="muted">{{ attr.note }}</p>
        </section>
      </main>

      <nav class="dock">
        <button type="button" :class="{ on: view==='study' }" @click="openView('study')">学习设置</button>
        <button type="button" :class="{ on: view==='data' }" @click="openView('data')">学习数据</button>
        <button type="button" :class="{ on: view==='settings' }" @click="openView('settings')">设置</button>
      </nav>
    </template>

    <section v-else class="session">
      <header class="sess-top">
        <button type="button" class="back" aria-label="退出" @click="requestLeave">
          <span class="back-icon" aria-hidden="true">←</span>
          <span class="back-text">退出</span>
        </button>
        <div class="sess-title">{{ session?.mode==='learn' ? '学习' : '复习' }} · {{ session?.bookTitle }}</div>
        <div class="sess-prog">{{ wordIndex + (phase==='done' ? 0 : 1) }} / {{ totalWords }}</div>
      </header>

      <div v-if="phase==='card' && currentStep" class="stage">
        <div class="card" role="button" tabindex="0" @click="revealed ? startWordQuiz() : revealCard()">
          <button v-if="canSpeakCurrent()" type="button" class="speak" title="朗读" aria-label="朗读" @click.stop="speakCurrent">
            <svg viewBox="0 0 24 24" width="20" height="20" aria-hidden="true"><path fill="currentColor" d="M3 10v4h4l5 5V5L7 10H3zm13.5 2c0-1.77-1.02-3.29-2.5-4.03v8.05c1.48-.73 2.5-2.25 2.5-4.02zM14 3.23v2.06c2.89.86 5 3.54 5 6.71s-2.11 5.85-5 6.71v2.06c4.01-.91 7-4.49 7-8.77s-2.99-7.86-7-8.77z"/></svg>
          </button>
          <p class="kicker">{{ revealed ? '释义' : '看词' }}</p>
          <h2 class="word">{{ currentStep.word.word }}</h2>
          <p class="ipa">{{ currentStep.word.ipa }}</p>
          <p v-if="currentStep.word.cet6" class="tag">六级</p>
          <p v-if="revealed" class="def">{{ currentStep.word.definition || '暂无释义，下面将直接拼写' }}</p>
          <p v-else class="hint">点击卡片或按空格查看释义</p>
        </div>
        <button v-if="revealed" class="primary" type="button" @click="startWordQuiz">开始作答</button>
      </div>

      <div v-else-if="phase==='quiz' && currentQ" class="stage quiz">
        <template v-if="currentQ.kind!=='spell'">
          <p class="kicker">
            {{ currentQ.kind==='en2zh' ? '看词选义' : '看义选词' }}
            <button v-if="canSpeakCurrent()" type="button" class="speak inline" title="朗读" aria-label="朗读" @click="speakCurrent">
              <svg viewBox="0 0 24 24" width="18" height="18" aria-hidden="true"><path fill="currentColor" d="M3 10v4h4l5 5V5L7 10H3zm13.5 2c0-1.77-1.02-3.29-2.5-4.03v8.05c1.48-.73 2.5-2.25 2.5-4.02zM14 3.23v2.06c2.89.86 5 3.54 5 6.71s-2.11 5.85-5 6.71v2.06c4.01-.91 7-4.49 7-8.77s-2.99-7.86-7-8.77z"/></svg>
            </button>
          </p>
          <h2 class="prompt">{{ currentQ.kind==='en2zh' ? currentQ.word : currentQ.definition }}</h2>
          <p v-if="currentQ.kind==='en2zh'" class="ipa">{{ currentQ.ipa }}</p>
          <div class="options">
            <button
              v-for="(opt, i) in currentQ.options" :key="opt+i"
              type="button"
              :class="{ opt: true, right: lastCorrect!==null && opt===currentQ.answer, wrong: lastCorrect===false && chosen===opt }"
              :disabled="lastCorrect!==null"
              @click="answerMCQ(opt)"
            ><span class="key">{{ i+1 }}</span>{{ opt }}</button>
          </div>
        </template>
        <template v-else>
          <p class="kicker">
            拼写 <span class="timer" :class="{ low: spellLeft<=5 }">{{ spellLeft }}s</span>
            <button v-if="canSpeakCurrent()" type="button" class="speak inline" title="朗读" aria-label="朗读" @click="speakCurrent">
              <svg viewBox="0 0 24 24" width="18" height="18" aria-hidden="true"><path fill="currentColor" d="M3 10v4h4l5 5V5L7 10H3zm13.5 2c0-1.77-1.02-3.29-2.5-4.03v8.05c1.48-.73 2.5-2.25 2.5-4.02zM14 3.23v2.06c2.89.86 5 3.54 5 6.71s-2.11 5.85-5 6.71v2.06c4.01-.91 7-4.49 7-8.77s-2.99-7.86-7-8.77z"/></svg>
            </button>
          </p>
          <p class="prompt def">{{ currentQ.definition || '根据提示写出单词' }}</p>
          <input id="spell-input" v-model="spellInput" :disabled="lastCorrect!==null" autocomplete="off" spellcheck="false" placeholder="在这里输入单词" />
          <button class="primary" type="button" :disabled="lastCorrect!==null" @click="answerSpell()">提交</button>
          <p v-if="lastCorrect===false" class="feedback bad">正确答案：{{ currentQ.word }}</p>
          <p v-else-if="lastCorrect===true" class="feedback ok">正确</p>
        </template>
        <button v-if="lastCorrect!==null" class="primary next" type="button" @click="nextQ">继续（Enter）</button>
      </div>

      <div v-else class="stage done">
        <h2>本组完成</h2>
        <p>答对 {{ scored }} 题，答错 {{ wrongs }} 题。</p>
        <button class="primary" type="button" @click="goHome">返回首页</button>
      </div>

      <div v-if="leaveAsk" class="mask">
        <div class="dialog">
          <p>确定退出吗？已经作答的进度会保留，未完成的词下次还可以再学。</p>
          <div class="actions">
            <button type="button" @click="leaveAsk=false">继续学习</button>
            <button type="button" class="primary" @click="goHome">退出</button>
          </div>
        </div>
      </div>
    </section>

    <div v-if="toast" class="toast">{{ toast }}</div>
  </div>
</template>

<style scoped>
.shell { height: 100%; display: flex; flex-direction: column; background: var(--bg); position: relative; }
.top {
  display: grid; grid-template-columns: 104px 1fr 104px; align-items: center;
  padding: 16px 20px 0; min-height: 56px;
}
.brand {
  grid-column: 2; justify-self: center;
  margin: 0; padding: 0; border: 0; background: transparent;
  font-size: 26px; font-weight: 800; letter-spacing: 0.18em; color: var(--accent);
}
.back {
  display: inline-flex; align-items: center; gap: 6px; justify-self: start;
  border: 1px solid var(--line); background: var(--paper); color: var(--ink);
  border-radius: 999px; padding: 6px 12px 6px 10px; font-size: 14px; font-weight: 650;
  box-shadow: var(--shadow);
}
.back:hover { border-color: var(--accent); color: var(--accent); }
.back-icon { font-size: 18px; line-height: 1; font-weight: 700; }
.sess-top .back { justify-self: start; }
main { flex: 1; display: flex; min-height: 0; padding: 36px 44px 10px; }
.home { flex: 1; display: flex; align-items: center; justify-content: center; }
.modules { display: grid; grid-template-columns: 1fr 1fr; gap: 22px; width: 100%; }
.module {
  border: 1px solid var(--line); border-radius: 22px; padding: 26px 28px;
  background: linear-gradient(160deg, #fffdf8, #faf5ec);
  box-shadow: var(--shadow); color: var(--ink); text-align: left;
  min-height: 250px; display: flex; flex-direction: column;
  transition: transform 0.15s, box-shadow 0.15s, border-color 0.15s;
}
.module:not(:disabled):hover { transform: translateY(-2px); border-color: var(--accent); box-shadow: 0 12px 28px rgba(31, 41, 51, 0.1); }
.module:disabled { opacity: 0.55; }
.module .label { font-size: 13px; font-weight: 700; letter-spacing: 0.16em; color: var(--accent); }
.module .num { font-size: 60px; font-weight: 700; line-height: 1; margin: 24px 0 6px; color: var(--accent); font-variant-numeric: tabular-nums; }
.module.review .num { color: #a33a1d; }
.module .hint { font-size: 15px; color: var(--muted); }
.module .caption { margin-top: auto; padding-top: 18px; border-top: 1px solid var(--line); font-size: 13px; color: var(--muted); }

.page { flex: 1; overflow: auto; background: var(--paper); border: 1px solid var(--line); border-radius: 16px; padding: 18px 24px; }
.page-head { display: flex; align-items: center; justify-content: space-between; }
.page h2 { margin: 0 0 6px; font-size: 20px; }
.page h3 { margin: 18px 0 10px; font-size: 13px; color: var(--muted); font-weight: 700; letter-spacing: 0.05em; }
.month-label { font-weight: 600; margin-left: 8px; letter-spacing: 0; }
.muted { color: var(--muted); line-height: 1.55; margin: 0 0 8px; font-size: 13px; }
.note { margin-top: 18px; }
.actions { display: flex; flex-wrap: wrap; gap: 8px; }
.actions button, .page button, .ghost {
  border: 1px solid var(--line); background: var(--paper); color: var(--ink);
  border-radius: 8px; padding: 7px 14px; font-size: 13px;
}
.ghost { padding: 5px 12px; color: var(--muted); }
.primary, .actions button.primary { background: var(--accent); color: #fff; border-color: var(--accent); }

.stack-frame { position: relative; display: inline-block; max-width: 100%; padding: 4px 0 78px; }
.stack { display: flex; align-items: stretch; height: 252px; max-width: 100%; overflow-x: auto; padding-right: 2px; }
.cover {
  border: 0; position: relative; overflow: hidden; text-align: left; flex-shrink: 0;
  box-shadow: 0 10px 24px rgba(31, 41, 51, 0.14);
}
.cover.front {
  width: 196px; height: 252px; border-radius: 14px 6px 6px 14px;
  padding: 16px 16px 18px; display: flex; flex-direction: column; justify-content: flex-end;
  z-index: 2;
}
.cover-mark {
  position: absolute; top: -6px; right: 4px; font-size: 108px; font-weight: 800;
  line-height: 1; opacity: 0.16; pointer-events: none;
}
.cover-badge {
  align-self: flex-start; margin-bottom: auto; font-size: 11px; letter-spacing: 0.08em;
  border: 1px solid currentColor; border-radius: 999px; padding: 1px 8px; opacity: 0.85;
}
.cover-title { font-size: 22px; font-weight: 750; line-height: 1.25; }
.cover-meta { margin-top: 8px; font-size: 13px; opacity: 0.8; }
.cover.sliver {
  width: 26px; height: 252px; margin-left: -4px; border-radius: 0 10px 10px 0;
  padding: 16px 4px; z-index: 1; transition: width 0.15s ease, margin 0.15s ease;
}
.cover.sliver:hover { width: 34px; }
.sliver-title {
  writing-mode: vertical-rl; text-orientation: mixed;
  font-size: 12px; font-weight: 650; letter-spacing: 0.08em;
  overflow: hidden; height: 100%;
}
.stack-actions {
  position: absolute; right: 0; bottom: 0;
  display: flex; flex-direction: column; align-items: flex-end; gap: 6px;
  max-width: min(100%, 440px);
}
.stack-actions-row { display: flex; gap: 8px; align-items: center; }
.template-hint { margin: 0; font-size: 12px; color: var(--muted); text-align: right; line-height: 1.4; }
.template-btn, .add-book {
  border: 1px solid var(--accent); border-radius: 8px; padding: 8px 14px;
  font-size: 13px; font-weight: 650; box-shadow: var(--shadow);
}
.template-btn { background: var(--paper); color: var(--accent); }
.template-btn:hover { background: var(--accent-soft); }
.add-book { background: var(--accent); color: #fff; }
.add-book:disabled, .template-btn:disabled { opacity: 0.6; }

.data-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; }
.data-grid.single { grid-template-columns: minmax(240px, 420px); }
.data-grid article { border: 1px solid var(--line); border-radius: 12px; padding: 12px 16px; }
.data-grid h4 { margin: 0 0 8px; font-size: 15px; }
.stat-row { display: flex; justify-content: space-between; padding: 3px 0; font-size: 13px; color: var(--muted); }
.stat-row strong { color: var(--ink); font-variant-numeric: tabular-nums; }

.week-chart, .calendar { border: 1px solid var(--line); border-radius: 12px; padding: 14px 16px; }
.legend { display: flex; gap: 18px; font-size: 12px; color: var(--muted); margin-bottom: 12px; }
.legend span { display: inline-flex; align-items: center; gap: 6px; }
.swatch { width: 10px; height: 10px; border-radius: 3px; display: inline-block; }
.swatch.learn { background: #c62828; }
.swatch.review { background: #bf7a1a; }
.week-bars { display: grid; grid-template-columns: repeat(7, 1fr); gap: 8px; }
.day-col { display: flex; flex-direction: column; align-items: center; }
.week-half { height: 62px; width: 100%; display: flex; justify-content: center; }
.week-half.up { align-items: flex-end; }
.week-half.down { align-items: flex-start; }
.bar { width: min(28px, 70%); }
.bar.learn { background: #c62828; border-radius: 4px 4px 0 0; }
.bar.review { background: #bf7a1a; border-radius: 0 0 4px 4px; }
.baseline { width: 100%; height: 1px; background: var(--line); }
.day-label { padding-top: 5px; font-size: 12px; color: var(--muted); }

.cal-head { display: grid; grid-template-columns: repeat(7, 1fr); gap: 6px; margin-bottom: 6px; }
.cal-head span { text-align: center; font-size: 12px; color: var(--muted); }
.cal-grid { display: grid; grid-template-columns: repeat(7, 1fr); gap: 6px; }
.cal-cell {
  position: relative; height: 44px; border: 1px solid var(--line);
  border-radius: 8px; overflow: hidden; display: flex; flex-direction: column;
}
.cal-cell.empty { background: transparent; border-color: transparent; }
.cal-cell.today { outline: 2px solid var(--accent); outline-offset: -2px; }
.cal-cell .half { flex: 1; }
.day-num {
  position: absolute; top: 2px; left: 5px; z-index: 2; font-size: 11px; color: var(--ink);
  font-variant-numeric: tabular-nums; text-shadow: 0 0 4px #fffdf8, 0 0 2px #fffdf8;
}
.cal-note { margin: 10px 0 0; font-size: 12px; color: var(--muted); }

.dock { display: flex; justify-content: space-evenly; align-items: center; padding: 10px 36px 16px; border-top: 1px solid var(--line); background: var(--bg); flex: 0 0 auto; }
.dock button {
  min-width: 118px; min-height: 44px; padding: 8px 14px; border: 1px solid var(--line);
  background: var(--paper); color: var(--muted); border-radius: 10px; font-size: 13px;
}
.dock button.on { border: 2px solid var(--accent); background: var(--accent-soft); color: var(--accent); font-weight: 700; padding: 7px 13px; }

.session { flex: 1; display: flex; flex-direction: column; min-height: 0; }
.sess-top { display: grid; grid-template-columns: auto 1fr 80px; align-items: center; padding: 10px 16px; border-bottom: 1px solid var(--line); background: var(--paper); }
.sess-title { text-align: center; font-weight: 600; }
.sess-prog { text-align: right; color: var(--muted); font-variant-numeric: tabular-nums; }
.stage { flex: 1; overflow: auto; display: flex; flex-direction: column; align-items: center; justify-content: center; padding: 24px; gap: 16px; }
.card { position: relative; width: min(560px, 100%); min-height: 280px; border: 1px solid var(--line); background: var(--paper); border-radius: 20px; box-shadow: var(--shadow); padding: 28px 24px; text-align: center; color: inherit; cursor: pointer; }
.kicker { margin: 0 0 8px; color: var(--accent); font-weight: 600; display: flex; align-items: center; justify-content: center; gap: 8px; }
.speak {
  position: absolute; top: 14px; right: 14px;
  width: 36px; height: 36px; border: 1px solid var(--line); border-radius: 999px;
  background: var(--paper); color: var(--accent); display: inline-flex; align-items: center; justify-content: center;
  box-shadow: var(--shadow);
}
.speak:hover { border-color: var(--accent); background: var(--accent-soft); }
.speak.inline { position: static; width: 28px; height: 28px; box-shadow: none; flex: 0 0 auto; }
.word { margin: 12px 0 6px; font-size: 36px; }
.ipa { color: var(--muted); margin: 0 0 8px; }
.tag { display: inline-block; font-size: 11px; background: var(--accent-soft); color: var(--accent); border-radius: 999px; padding: 1px 8px; }
.def { font-size: 18px; line-height: 1.5; margin: 18px 0 0; }
.card .hint { color: var(--muted); margin-top: auto; padding-top: 24px; }
.prompt { margin: 0 0 14px; font-size: 26px; line-height: 1.35; text-align: center; max-width: 640px; }
.prompt.def { font-size: 20px; font-weight: 500; }
.quiz { align-items: stretch; max-width: 640px; margin: 0 auto; width: 100%; }
.options { display: grid; gap: 8px; width: 100%; }
.opt { text-align: left; border: 1px solid var(--line); background: var(--paper); border-radius: 10px; padding: 10px 12px; display: flex; gap: 10px; }
.opt .key { flex: 0 0 20px; color: var(--muted); font-weight: 600; }
.opt.right { border-color: var(--ok); background: #e8f6ef; }
.opt.wrong { border-color: var(--danger); background: #fdecea; }
#spell-input { width: 100%; border: 1px solid var(--line); border-radius: 8px; padding: 10px 12px; font-size: 20px; background: #fff; }
.timer { font-variant-numeric: tabular-nums; }
.timer.low { color: var(--danger); }
.feedback { margin: 8px 0 0; font-weight: 600; }
.feedback.ok { color: var(--ok); }
.feedback.bad { color: var(--danger); }
.next { margin-top: 8px; }
.done { text-align: center; }
.mask { position: absolute; inset: 0; background: rgba(31, 41, 51, 0.28); display: flex; align-items: center; justify-content: center; }
.dialog { width: min(400px, calc(100% - 40px)); background: var(--paper); border-radius: 14px; padding: 20px; box-shadow: var(--shadow); }
.dialog p { margin: 0 0 16px; line-height: 1.5; }
.toast { position: fixed; bottom: 70px; left: 50%; transform: translateX(-50%); background: var(--ink); color: white; padding: 8px 14px; border-radius: 999px; font-size: 13px; z-index: 5; }
button:disabled { cursor: default; }
</style>
