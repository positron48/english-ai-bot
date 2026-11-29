const catalog = [
  { id: 'card', name: 'Карточка слова', message: 'Создаю карточку слова…', duration: '3,6', tint: '#e1e9d1', mist: '#f5f3db',
    storyDescription: 'Карточка вылетает из блокнота, переворачивается в воздухе и заполняется двумя строчками.',
    description: 'Lumi водит карандашом по странице. Рядом появляется карточка с рисунком, и на ней проступают две строчки.' },
  { id: 'plan', name: 'План тренировок', message: 'Собираю план тренировок…', duration: '4,2', tint: '#e8e4c9', mist: '#f8f3db',
    storyDescription: 'Огонёк проходит четыре отметки на карте. У флажка расходится золотое кольцо.',
    description: 'Lumi сверяется с компасом. Путь от занятия к занятию постепенно доходит до флажка на карте.' },
  { id: 'search', name: 'Поиск слова', message: 'Ищу значение слова…', duration: '3,8', tint: '#dbe9dd', mist: '#edf2df',
    storyDescription: 'Блик скользит по стеклу лупы. На найденной строке словаря выдвигается закладка с буквами.',
    description: 'Lumi ведёт лупой над раскрытым словарём. Подсветка скользит по строчкам, пока он ищет нужное значение.' },
  { id: 'check', name: 'Проверка ответа', message: 'Проверяю ответ…', duration: '3,4', tint: '#ede3d0', mist: '#fbefdd',
    storyDescription: 'Lumi ставит отметку карандашом. Рядом опускается печать, расправляются ленты и появляется галочка.',
    description: 'Lumi перебирает пункты в списке. Карандаш покачивается, а рядом в два штриха появляется галочка.' },
  { id: 'dialogue', name: 'Подготовка диалога', message: 'Готовлю реплику…', duration: '4,0', tint: '#e9dedf', mist: '#f6ebdd',
    storyDescription: 'Lumi приподнимает чашку. Струйка пара завивается в облачко, в котором по очереди загораются три точки.',
    description: 'Пока собеседник подбирает слова, Lumi приподнимает чашку. Над ней вьётся пар, а в облачке оживают три точки.' },
  { id: 'audio', name: 'Разбор аудио', message: 'Слушаю запись…', duration: '3,2', tint: '#dbe6e7', mist: '#edf2e7',
    storyDescription: 'Две звуковые волны бегут к уху Lumi. Ладонь слегка поднимается и опускается в такт записи.',
    description: 'Lumi чуть поднимает и опускает ладонь у уха. Звуковая волна бежит к нему в такт записи.' },
  { id: 'book', name: 'Чтение', message: 'Открываю текст…', duration: '3,8', tint: '#e5e8d2', mist: '#fbf3db',
    storyDescription: 'Lumi переворачивает страницу. Медная закладка опускается в сгиб книги.' },
  { id: 'journal', name: 'Дневник занятий', message: 'Открываю дневник занятий…', duration: '4,0', tint: '#e4e8d9', mist: '#f3f2dc',
    storyDescription: 'Lumi пишет в дневнике. На календаре загорается день, затем вырастают три столбика.' },
  { id: 'welcome', name: 'Приветствие', message: 'Вхожу через Telegram…', duration: '3,2', tint: '#f0e4cc', mist: '#fbf3dd',
    storyDescription: 'Lumi приветствует вас взмахом лапки. На хвостике вспыхивает тёплый огонёк.' },
  { id: 'clap', name: 'Хлопки', message: 'Тренировка завершена', duration: '1,9', once: true, tint: '#e4ebd8', mist: '#f7f6df',
    storyDescription: 'Lumi дважды хлопает лапками, поздравляя с завершённой тренировкой.' },
  { id: 'support', name: 'Жест поддержки', message: 'Ещё одна попытка?', duration: '1,8', once: true, tint: '#e1e9dd', mist: '#f6f4e3',
    storyDescription: 'После трудной тренировки Lumi поднимает большой палец и задерживает лапку в этом положении.' },
  { id: 'trophy', name: 'Кубок', message: 'Маршрут пройден', duration: '2,4', once: true, tint: '#eee3c7', mist: '#fbf4db',
    storyDescription: 'Lumi поднимает кубок. По золоту пробегает блик, и кубок остаётся вверху.' },
];

const el = id => document.getElementById(id);
const motion = el('motion');
const size = el('size');
const stage = el('stage');
const hero = el('hero-art');
const reduced = matchMedia('(prefers-reduced-motion: reduce)');
const editions = document.querySelectorAll('[data-edition]');
let edition;
let scenes = [];
let tiles = [];
let current = 0;
let motionOverride = false;
motion.checked = !reduced.matches;

function asset(id, variant) {
  const directory = edition === 'story' ? 'assets/story/' : 'assets/';
  return directory + id + (variant === 'full' ? '' : '-' + variant) + '.webp';
}

function showArt() {
  const scene = scenes[current];
  hero.src = asset(scene.id, motion.checked ? 'full' : 'still');
  el('replay').hidden = !(scene.once && motion.checked);
  for (const [i, tile] of tiles.entries()) {
    tile.querySelector('img').src = asset(scenes[i].id, motion.checked ? 'compact' : 'still');
  }
}

function downloadLink() {
  const id = scenes[current].id;
  const link = el('download-scene');
  link.href = asset(id, size.value);
  link.download = 'lumi-' + edition + '-' + id + '-' + (size.value === 'compact' ? '168' : '336') + '.webp';
}

function showScene(index) {
  current = (index + scenes.length) % scenes.length;
  const scene = scenes[current];
  el('scene-title').textContent = scene.name;
  el('sample').textContent = scene.message;
  el('description').textContent = edition === 'story' ? scene.storyDescription : scene.description;
  el('playback').textContent = scene.once ? 'один раз' : 'за цикл';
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

function createTile(scene, i) {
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
}

function readSelection() {
  const selected = new URLSearchParams(location.search).get('version') === 'release' ? 'release' : 'story';
  if (selected !== edition) {
    edition = selected;
    scenes = edition === 'story' ? catalog : catalog.filter(scene => scene.description);
    el('tiles').replaceChildren();
    tiles = scenes.map(createTile);
  }
  for (const button of editions) button.setAttribute('aria-pressed', String(button.dataset.edition === edition));
  const i = scenes.findIndex(scene => '#' + scene.id === location.hash);
  showScene(i < 0 ? 0 : i);
}

el('replay').addEventListener('click', () => {
  hero.src = asset(scenes[current].id, 'full');
});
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
for (const button of editions) button.addEventListener('click', () => {
  const url = new URL(location.href);
  url.searchParams.set('version', button.dataset.edition);
  const scene = scenes[current];
  url.hash = button.dataset.edition === 'release' && !scene.description ? catalog[0].id : scene.id;
  history.replaceState(null, '', url);
  readSelection();
});
window.addEventListener('hashchange', readSelection);
window.addEventListener('popstate', readSelection);
readSelection();
