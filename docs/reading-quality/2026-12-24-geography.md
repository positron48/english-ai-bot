# Испанское чтение 24 декабря 2026 года

После жалобы №87 на «Mapa gallego» мы пересмотрели сам принцип отбора. Первая правка обновила перевод, словарь и вопросы, но диалог по-прежнему сводился к перечислению провинций. По решению пользователя этот текст и ещё 26 подобных убраны из общего чтения.

В каталоге проверены названия и выполнен поиск по содержанию всех 287 испанских текстов. Кандидатов прочитали целиком. Убирали тексты, в которых задание сводилось к запоминанию названий, дат или фактов о местности. Включили также списки соответствий между регионами и языками, полицейскими службами или музеями. Сохранили ситуации, где место влияет на действие, и статьи, которые объясняют причины и последствия.

Например, в «El paraguas rojo» Марта в Луго принимает незнакомку за тётю из-за красного зонта. В «Viaje a Canarias» героиня выбирает время звонка с учётом разницы во времени. Оба текста остались в курсе.

Из общего каталога удалены три текста A0 и 24 текста A1. Осталось 260 текстов. Список ниже сохраняет исходные ID на случай отдельной работы над географией Испании. Отдельный раздел не создавался.

| Уровень | Текст | ID до удаления |
| --- | --- | --- |
| A0 | Mapa de España | `free_es_a0_mapa_de_espa_a_1782240876` |
| A0 | Islas de España | `free_es_a0_islas_de_espa_a_1782240917` |
| A0 | Madrid es capital | `free_es_a0_madrid_es_capital_1782924461` |
| A1 | Mapa de lenguas | `free_es_a1_mapa_de_lenguas_1782924515` |
| A1 | Policías en el norte | `free_es_a1_polic_as_en_el_norte_1782924548` |
| A1 | Ciudades en tarjetas | `free_es_a1_ciudades_en_tarjetas_1782924572` |
| A1 | Ceuta y Melilla | `free_es_a1_ceuta_y_melilla_1782924578` |
| A1 | Cinco nombres azules | `free_es_a1_cinco_nombres_azules_1782924588` |
| A1 | Delta del Ebro | `free_es_a1_delta_del_ebro_1782924595` |
| A1 | La Meseta central | `free_es_a1_la_meseta_central_1782924596` |
| A1 | Dibujo del Sistema Central | `free_es_a1_dibujo_del_sistema_central_1782924598` |
| A1 | Teide en Tenerife | `free_es_a1_teide_en_tenerife_1782924604` |
| A1 | Red de espacios protegidos | `free_es_a1_red_de_espacios_protegidos_1782924611` |
| A1 | Monfragüe en Extremadura | `free_es_a1_monfrag_e_en_extremadura_1782924614` |
| A1 | Tres provincias de Aragón | `free_es_a1_tres_provincias_de_arag_n_1782924639` |
| A1 | Navarra foral | `free_es_a1_navarra_foral_1782924646` |
| A1 | Baleares en el Mediterráneo | `free_es_a1_baleares_en_el_mediterr_neo_1782924650` |
| A1 | Canarias en el Atlántico | `free_es_a1_canarias_en_el_atl_ntico_1782924651` |
| A1 | Toledo como capital | `free_es_a1_toledo_como_capital_1782924656` |
| A1 | Ciudades de una ruta | `free_es_a1_ciudades_de_una_ruta_1782924663` |
| A1 | Cuatro provincias catalanas | `free_es_a1_cuatro_provincias_catalanas_1782924666` |
| A1 | Comunidad Valenciana en clase | `free_es_a1_comunidad_valenciana_en_clase_1782924668` |
| A1 | Capital de Extremadura | `free_es_a1_capital_de_extremadura_1782924673` |
| A1 | Monfragüe en Cáceres | `free_es_a1_monfrag_e_en_c_ceres_1782924676` |
| A1 | Mapa gallego | `free_es_a1_mapa_gallego_1782924683` |
| A1 | No son Andalucía | `free_es_a1_no_son_andaluc_a_1782924696` |
| A1 | Museos en ciudades | `free_es_a1_museos_en_ciudades_1782924737` |

## Проверка и выпуск

Исходники до удаления доступны в коммите курса `c7c3b56f`. В коммите `99eddbc5` удалены документы и их отдельные каталоги с аудио и обложками. В приложение изменения вошли в коммите `e37b391a` и [релизе 0.12.260](https://github.com/positron48/english-ai-bot/actions/runs/51559202542).

Сверены исходный и встроенный каталоги, порядок оставшихся текстов, уровни и пути к медиафайлам. Прошли `reading-validate`, тесты чтения, синхронизации, грамматики и тренировок. До выпуска SQL подтвердил 287 ожидаемых ID, включая 27 удаляемых, и 23 связанные записи прогресса. Удаление их при импорте согласовано с пользователем.

По просьбе пользователя ожидание CI остановлено. Импорт ещё не выполнялся. Перед импортом проверить готовность образа, точное совпадение ID с исходным каталогом и отсутствие постороннего прогресса без текста. Если в production уже 260 ожидаемых ID, повторный импорт не нужен. Если в БД остаётся прежний каталог, после сверки пробного импорта выполнить только для испанского курса:

```bash
ssh home-ru-admin 'kubectl -n linglow exec deploy/linglow -- /app/import_learning_content --course-code=es_ru --commit'
```

Проверить 260 оставшихся ID и отсутствие записей прогресса по 27 удалённым текстам. Повторный релиз не требуется.
