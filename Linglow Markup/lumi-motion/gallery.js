const scenes = [
  { id: 'card', name: 'Карточка слова', message: 'Создаю карточку слова…', duration: '3,6', tint: '#e1e9d1', mist: '#f5f3db',
    description: 'Lumi водит карандашом по странице. Рядом появляется карточка с рисунком, и на ней проступают две строчки.' },
  { id: 'plan', name: 'План тренировок', message: 'Собираю план тренировок…', duration: '4,2', tint: '#e8e4c9', mist: '#f8f3db',
    description: 'Lumi сверяется с компасом. Путь от занятия к занятию постепенно доходит до флажка на карте.' },
  { id: 'search', name: 'Поиск слова', message: 'Ищу значение слова…', duration: '3,8', tint: '#dbe9dd', mist: '#edf2df',
    description: 'Lumi ведёт лупой над раскрытым словарём. Подсветка скользит по строчкам, пока он ищет нужное значение.' },
  { id: 'check', name: 'Проверка ответа', message: 'Проверяю ответ…', duration: '3,4', tint: '#ede3d0', mist: '#fbefdd',
    description: 'Lumi перебирает пункты в списке. Карандаш покачивается, а рядом в два штриха появляется галочка.' },
  { id: 'dialogue', name: 'Подготовка диалога', message: 'Готовлю реплику…', duration: '4,0', tint: '#e9dedf', mist: '#f6ebdd',
    description: 'Пока собеседник подбирает слова, Lumi приподнимает чашку. Над ней вьётся пар, а в облачке оживают три точки.' },
  { id: 'audio', name: 'Разбор аудио', message: 'Слушаю запись…', duration: '3,2', tint: '#dbe6e7', mist: '#edf2e7',
    description: 'Lumi чуть поднимает и опускает ладонь у уха. Звуковая волна бежит к нему в такт записи.' },
];

const el = id => document.getElementById(id);
const motion = el('motion');
const size = el('size');
const stage = el('stage');
const hero = el('hero-art');
const reduced = matchMedia('(prefers-reduced-motion: reduce)');
let current = 0;
let motionOverride = false;
motion.checked = !reduced.matches;

function asset(id, variant) {
  return 'assets/' + id + (variant === 'full' ? '' : '-' + variant) + '.webp';
}

function showArt() {
  const scene = scenes[current];
  hero.src = asset(scene.id, motion.checked ? 'full' : 'still');
  for (const [i, tile] of tiles.entries()) {
    tile.querySelector('img').src = asset(scenes[i].id, motion.checked ? 'compact' : 'still');
  }
}

function downloadLink() {
  const id = scenes[current].id;
  const link = el('download-scene');
  link.href = asset(id, size.value);
  link.download = 'lumi-' + id + '-' + (size.value === 'compact' ? '168' : '336') + '.webp';
}

function showScene(index) {
  current = (index + scenes.length) % scenes.length;
  const scene = scenes[current];
  el('scene-title').textContent = scene.name;
  el('sample').textContent = scene.message;
  el('description').textContent = scene.description;
  el('duration').textContent = scene.duration + ' с';
  el('position').textContent = 'Сцена ' + String(current+1).padStart(2,'0') + ' / ' + String(scenes.length).padStart(2,'0');
  stage.style.setProperty('--tint', scene.tint);
  stage.style.setProperty('--mist', scene.mist);
  for (const [i, tile] of tiles.entries()) tile.setAttribute('aria-pressed', String(i === current));
  showArt();
  downloadLink();
}

function choose(index, returnToPreview = false) {
  showScene(index);
  // replaceState also works without adding a history entry for every carousel step.
  const hash = '#' + scenes[current].id;
  try { history.replaceState(null, '', hash); } catch { location.hash = hash; }
  if (returnToPreview && stage.getBoundingClientRect().bottom < 120) {
    stage.scrollIntoView({block: 'start', behavior: reduced.matches ? 'instant' : 'smooth'});
  }
}

const tiles = scenes.map((scene,i) => {
  const button = document.createElement('button');
  button.type = 'button';
  button.className = 'tile';
  button.setAttribute('aria-controls', 'preview');
  button.style.setProperty('--tint', scene.tint);
  button.innerHTML = '<span class="tile-art"><img width="168" height="168" loading="lazy" alt=""></span>' +
    '<span class="picked" aria-hidden="true"><svg class="icon"><use href="#check"/></svg></span><span class="tile-name"></span>';
  button.querySelector('.tile-name').textContent = scene.name;
  button.addEventListener('click', () => choose(i, true));
  el('tiles').append(button);
  return button;
});

function readHash() {
  const i = scenes.findIndex(scene => '#' + scene.id === location.hash);
  showScene(i < 0 ? 0 : i);
}

el('previous').addEventListener('click', () => choose(current - 1));
el('next-scene').addEventListener('click', () => choose(current + 1));
size.addEventListener('change', downloadLink);
motion.addEventListener('change', () => { motionOverride = true; showArt(); });
reduced.addEventListener('change', () => {
  if (!motionOverride) { motion.checked = !reduced.matches; showArt(); }
});
for (const id of ['sunny','night']) el(id).addEventListener('click', () => {
  stage.classList.toggle('dark', id === 'night');
  for (const mode of ['sunny','night']) el(mode).setAttribute('aria-pressed', String(mode === id));
});
window.addEventListener('hashchange', readHash);
readHash();
