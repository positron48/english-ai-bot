// Run capture.mjs first. Pass the original 36-second instrumental WAV as argv[2].
// With --proof, only render stills. With no WAV, reuse the published bilingual mix.
import { createRequire } from 'node:module'
import { spawn, execFileSync } from 'node:child_process'
import { once } from 'node:events'
import { mkdir, writeFile } from 'node:fs/promises'
import { resolve, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = fileURLToPath(new URL('../..', import.meta.url))
const { chromium } = createRequire(join(root, 'webapp/package.json'))('playwright')
const work = join(root, '.local/tour-work')
const out = join(root, 'webapp/public/tour')
const proof = process.argv[2] === '--proof'
const music = process.argv[2] && !proof ? resolve(process.argv[2]) : null
await mkdir(work, { recursive: true })
const browser = await chromium.launch()
const fps = 30
const filenames = ['journey', 'words', 'words-after', 'reading', 'reading-after', 'city', 'city-after']
const copy = {
  ru: [
    ['АНГЛИЙСКИЙ И ИСПАНСКИЙ', 'От первых слов', 'до разговора'],
    ['Маршрут дня', 'С чего\nначать?', 'Lumi уже собрал задания.\nСегодня первая остановка —\nновые слова.'],
    ['Карточки', 'El mercado', 'По-испански это «рынок».\nВыберите перевод, чтобы\nувидеть слово в предложении.'],
    ['Чтение', 'Слышите\nзнакомое слово?', '«На этой фотографии рынок\nпод открытым небом».\nПослушайте первую фразу.'],
    ['Словарь', 'Вспомните\nперевод', 'Нажмите на слово в рассказе.\nВ карточке есть перевод,\nартикль и пример.'],
    ['Город', 'Куда дальше?', 'Каждый район — новый\nуровень языка. Заглянем\nв Barrio Vivo.'],
    ['Грамматика', 'Al mercado', 'Как сказать «на рынок»?\nПредлог a и артикль el\nсливаются в одно слово — al.'],
    ['ВХОД ЧЕРЕЗ TELEGRAM ИЛИ GOOGLE', 'Попробуйте', 'сами'],
  ],
  en: [
    ['ENGLISH AND SPANISH', 'From first words', 'to conversation'],
    ['Daily route', 'Where to\nstart?', 'Lumi has a plan for today.\nOur first stop is a set of\nnew words.'],
    ['Flashcards', 'El mercado', 'That’s Spanish for “market”.\nPick the Russian translation\nto see it in a sentence.'],
    ['Reading', 'Hear a word\nyou know?', '“The photo shows an open-air\nmarket.” Listen to the first\nline of the story.'],
    ['Dictionary', 'Need a hint?', 'Tap a word in the story to\nsee its meaning, article and\nan example sentence.'],
    ['The city', 'Where next?', 'Each district represents a\nlanguage level. Let’s visit\nBarrio Vivo.'],
    ['Grammar', 'Al mercado', 'Going to the market?\nIn Spanish, a and el join\nto make one word, al.'],
    ['SIGN IN WITH TELEGRAM OR GOOGLE', 'Try your', 'first lesson'],
  ],
}
const sceneStart = [0, 3.55, 8, 13.2, 18.2, 22.65, 27.2, 31.7]
if (!proof && music) {
  // Repeat a phrase of the instrumental under the reading, and duck for the course recording.
  execFileSync('ffmpeg', ['-y', '-loglevel', 'error', '-i', music, '-i', join(out, 'market.mp3'),
    '-filter_complex', [
      '[0:a]asplit[part1][part2]',
      '[part1]atrim=0:17.2[a]',
      '[part2]atrim=start=8.0235,asetpts=PTS-STARTPTS[b]',
      '[a][b]acrossfade=d=0.12:c1=tri:c2=tri,atrim=0:36,afade=t=out:st=34.55:d=1.45,' +
        "volume='1-0.8*clip((t-13.7)/0.42,0,1)*clip((17.56-t)/0.55,0,1)':eval=frame[bed]",
      '[1:a]aresample=48000,volume=1.15,adelay=14250:all=1[voice]',
      '[bed][voice]amix=inputs=2:duration=first:normalize=0,alimiter=limit=0.90:level=false:latency=1',
    ].join(';'), '-c:a', 'aac', '-b:a', '160k', join(work, 'tour.m4a')])
} else if (!proof) {
  execFileSync('ffmpeg', ['-y', '-loglevel', 'error', '-i', join(out, 'linglow-ru.mp4'), '-vn', '-c:a', 'copy', join(work, 'tour.m4a')])
}

async function render(lang) {
  const page = await browser.newPage()
  const images = Object.fromEntries(filenames.map(id => [id, '.local/tour-frames/' + lang + '-' + id + '.png']))
  images.coast = 'webapp/public/tour/coast.webp'
  for (const id of ['welcome', 'map', 'reading-book', 'with-pencil-and-checklist', 'teacher', 'happy']) {
    images[id] = 'webapp/src/assets/linglow/art/lumi-' + id + '.png'
  }
  await page.route('**/*', route => {
    const path = new URL(route.request().url()).pathname
    return path === '/' ? route.fulfill({ contentType: 'text/html', body: '<canvas width="1920" height="1080"></canvas>' }) :
      route.fulfill({ path: join(root, path) })
  })
  await page.goto('http://linglow.local/')
  await page.evaluate(async ({ images, sceneStart, script }) => {
    const canvas = document.querySelector('canvas')
    const c = canvas.getContext('2d', { alpha: false })
    const assets = {}
    await Promise.all(Object.entries(images).map(async ([id, url]) => {
      const image = new Image()
      image.src = url
      await image.decode()
      assets[id] = image
    }))
    for (const family of ['Lora', 'Inter']) {
      for (const [subset, unicodeRange] of [['cyrillic', 'U+0400-04FF'], ['latin', 'U+0000-03FF,U+2000-206F']]) {
        const font = new FontFace(family, 'url(/webapp/public/fonts/' + family.toLowerCase() + '-' + subset + '.woff2)',
          { weight: '400 700', unicodeRange })
        document.fonts.add(await font.load())
      }
    }
    const ink = '#203d32', green = '#3a7044', gold = '#edb745', paper = '#fffaef'
    const ease = x => 1 - (1 - Math.min(1, Math.max(x, 0))) ** 3
    function box(x, y, w, h, r, color) {
      c.beginPath()
      c.roundRect(x, y, w, h, r)
      c.fillStyle = color
      c.fill()
    }
    function text(str, x, y, size, face, weight, color = ink, max = 1600) {
      c.font = weight + ' ' + size + 'px ' + face
      c.letterSpacing = (face === 'Lora' ? -size * 0.035 : -0.5) + 'px'
      c.fillStyle = color
      for (const row of str.split('\n')) {
        c.fillText(row, x, y, max)
        y += Math.round(size * (face === 'Lora' ? 1.12 : 1.42))
      }
    }
    function ring(x, y, start, time) {
      const t = (time - start) / 0.68
      if (t <= 0 || t >= 1) return
      c.save()
      c.globalAlpha *= Math.sin(Math.PI * t)
      c.lineWidth = 6
      c.strokeStyle = '#b86808'
      c.fillStyle = '#f9c75880'
      c.beginPath()
      c.arc(x, y, 14 + 39 * ease(t), 0, Math.PI * 2)
      c.fill()
      c.stroke()
      c.restore()
    }
    function card(key, x, y, w, h, cx, cy, width, time) {
      const height = width * h / w
      const left = cx - width / 2, top = cy - height / 2
      c.save()
      c.shadowColor = '#23341633'
      c.shadowBlur = 50
      c.shadowOffsetY = 26
      box(left, top, width, height, 30, '#fff8ec')
      c.restore()
      c.save()
      c.clip()
      c.drawImage(assets[key], x * 1.5, y * 1.5, w * 1.5, h * 1.5, left, top, width, height)
      c.restore()
      const tap = (tx, ty, start) => ring(left + (tx - x) * width / w, top + (ty - y) * width / w, start, time)
      if (key === 'journey') tap(532, 583, 7.24)
      if (key === 'words') tap(945, 167, 9.42)
      if (key === 'reading') {
        tap(1208, 442, 13.62)
        tap(703, 444, 17.45)
      }
      if (key === 'city') tap(603, 308, 26.38)
    }
    function scene(i, time, cover = false) {
      const elapsed = time - sceneStart[i]
      const entry = ease(elapsed / 0.6)
      const [tag, title, detail] = script[i]
      box(0, 0, 1920, 1080, 0, i === 0 || i === 7 ? paper : i % 2 === 0 ? '#f5efdd' : '#e5efdf')
      c.save()
      if (i === 0 || i === 7) {
        c.drawImage(assets.coast, -30, 0, 2160, 1080)
        const gradient = c.createLinearGradient(480, 0, 1130, 0)
        gradient.addColorStop(0, paper)
        gradient.addColorStop(.4, '#fffaeff5')
        gradient.addColorStop(1, '#fffaef00')
        c.fillStyle = gradient
        c.fillRect(0, 0, 1130, 1080)
        const guide = assets[i === 7 ? 'welcome' : 'map']
        const size = i === 7 ? 450 : 405
        c.drawImage(guide, 1080, 308 + Math.sin(elapsed * 1.9) * 13, size, size * guide.height / guide.width)
        text('Linglow', 103, 210, 78, 'Lora', 700)
        box(105, 311, 54, 4, 2, gold)
        text(tag, 180, 325, 29, 'Inter', 700, green)
        c.translate(0, cover ? 0 : 20 * (1 - entry))
        text(title, 100, 495, 104, 'Lora', 600, ink, 815)
        text(detail, 100, 619, 104, 'Lora', 600, green, 825)
        box(113, 662, 620 * (cover ? 1 : entry), 8, 4, gold)
        if (i === 7) {
          text('linglow.qantrix.ru', 104, 826, 54, 'Inter', 600, green)
          text('@linglow_bot', 104, 892, 39, 'Inter', 500)
        }
      } else {
        text('Linglow', 92, 116, 56, 'Lora', 700)
        text('0' + i + '   /   06', 94, 210, 29, 'Inter', 600, green)
        for (let j = 1; j <= 6; j++) box(95 + (j - 1) * 70, 239, 60, 7, 4, j <= i ? green : '#ced7c1')
        c.translate(0, 28 * (1 - entry))
        text(tag.toUpperCase(), 94, 357, 30, 'Inter', 700, green)
        text(title, 90, 460, 78, 'Lora', 600, ink, 595)
        text(detail, 94, title.includes('\n') ? 649 : 579, 39, 'Inter', 450, ink, 595)
        const pose = ['','map','happy','reading-book','with-pencil-and-checklist','map','teacher'][i]
        const img = assets[pose]
        c.drawImage(img, 85, 793 + Math.sin(time * 2) * 6, 215, 215 * img.height / img.width)
        c.translate(65 * (1 - entry), 0)
        if (i === 1) card('journey', 403, 97, 854, 612, 1290, 532, 1100, time)
        if (i === 2) {
          const correct = time >= 10.02
          const height = correct ? 486 : 302
          card(correct ? 'words-after' : 'words', 404, 0, 852, height, 1290, 404 + (correct ? 119 : 0), 1100, time)
        }
        if (i === 3) card('reading', 405, 0, 850, 683, 1290, 542, 1100, time)
        if (i === 4) card('reading-after', 321, 299, 798, 342, 1290, 521, 1100, time)
        if (i === 5) card('city', 465, 0, 730, 940, 1290, 540, 760, time)
        if (i === 6) card('city-after', 403, 0, 854, 417, 1290, 523, 1100, time)
      }
      c.restore()
    }
    window.render = (time, cover) => {
      const i = sceneStart.findLastIndex(start => start <= time)
      const elapsed = time - sceneStart[i]
      if (i > 0 && elapsed < .28) {
        scene(i - 1, time)
        c.globalAlpha = ease(elapsed / .28)
      }
      scene(i, time, cover)
      c.globalAlpha = 1
      return canvas.toDataURL('image/jpeg', 0.94).split(',')[1]
    }
  }, { images, sceneStart, script: copy[lang] })

  const frame = async (time, cover = false) => Buffer.from(await page.evaluate(([t, c]) => window.render(t, c), [time, cover]), 'base64')
  if (proof) {
    for (const t of [2, 6, 9, 11, 16, 20, 25, 30, 34]) await writeFile(join(work, lang + '-' + t + '.jpg'), await frame(t))
  } else {
    const encoder = spawn('ffmpeg', ['-loglevel', 'error', '-y', '-f', 'image2pipe', '-framerate', String(fps), '-c:v', 'mjpeg', '-i', '-',
      '-i', join(work, 'tour.m4a'), '-vf', 'scale=in_range=full:out_range=tv:out_color_matrix=bt709,format=yuv420p',
      '-c:v', 'libx264', '-preset', 'fast', '-crf', '18', '-threads', '4', '-colorspace', 'bt709', '-color_primaries', 'bt709',
      '-color_trc', 'bt709', '-c:a', 'copy', '-movflags', '+faststart', '-t', '36', join(out, 'linglow-' + lang + '.mp4')], {stdio: ['pipe', 'inherit', 'inherit']})
    const done = once(encoder, 'close')
    for (let n = 0; n < fps * 36; n++) if (!encoder.stdin.write(await frame(n / fps))) await once(encoder.stdin, 'drain')
    encoder.stdin.end()
    if ((await done)[0]) throw Error('Encoding failed')
  }
  if (lang === 'en') {
    execFileSync('ffmpeg', ['-loglevel', 'error', '-y', '-i', '-', '-vf', 'scale=1200:675,crop=1200:630', '-q:v', '3', join(out, 'preview.jpg')], {input: await frame(1.2, true)})
  }
  await page.close()
}
try {
  await Promise.all(['ru', 'en'].map(render))
} finally {
  await browser.close()
}
