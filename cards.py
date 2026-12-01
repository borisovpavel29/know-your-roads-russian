from pathlib import Path
import ast
import sys

source = Path("Source And Modders Guide/flash")
sys.path.insert(0, str(source))
import avm

original = next(node for node in ast.parse(source.joinpath("mapov.py").read_text(encoding="utf-8")).body
                if isinstance(node, ast.FunctionDef) and node.name == "setloc")
dictionary = {}
for line in """City|Город
Town|Посёлок
Settlement|Поселение
Cave|Пещера
Camp|Лагерь
Fort|Форт
Nordic Ruin|Нордские руины
Dwemer Ruin|Двемерские руины
Shipwreck|Затонувший корабль
Grove|Роща
Landmark|Ориентир
Dragon Lair|Логово дракона
Farm|Ферма
Wood Mill|Лесопилка
Mine|Шахта
Imperial Camp|Имперский лагерь
Stormcloak Camp|Лагерь Братьев Бури
Standing Stone|Камень-хранитель
Wheat Mill|Мельница
Smelter|Плавильня
Stable|Конюшня
Imperial Tower|Имперская башня
Clearing|Поляна
Pass|Перевал
Altar|Алтарь
Rock|Скала
Lighthouse|Маяк
Orc Stronghold|Орочья крепость
Giant Camp|Лагерь великанов
Shack|Хижина
Nordic Tower|Нордская башня
Nordic Dwelling|Нордское жилище
Docks|Причал
Daedric Shrine|Святилище даэдра
Castle|Замок
Dungeon|Подземелье
SOLDIERS|СОЛДАТЫ
LEVEL|УРОВЕНЬ
SMITH|КУЗНЕЦ
ALCHEMIST|АЛХИМИК
SPELLS|ЗАКЛИНАНИЯ
GOODS|ТОВАРЫ
INN|ТАВЕРНА
FLETCHER|ЛУЧНИК
JEWELER|ЮВЕЛИР
CLOTHIER|ПОРТНОЙ
FENCE|СКУПЩИК
STABLES|КОНЮШНИ
CARRIAGE|ПОВОЗКА
WIZARD|МАГ
TRAINER|УЧИТЕЛЬ
TRAINERS|УЧИТЕЛЯ
RESIDENTS|ЖИТЕЛИ
ENEMIES|ВРАГИ
SCALES|МАСШТАБИРУЕТСЯ
BOSS|ГЛАВАРЬ
REWARD|НАГРАДА
PLACE|ТИП МЕСТА""".splitlines():
    key, value = line.split("|")
    dictionary[key] = value

text = ast.unparse(original)
assert text.count("kd = '' + e[3]") == 1
assert text.count("rows.push([c[0], c[1], '' + c[2]])") == 1
text = text.replace(
    "def setloc(m):\n",
    "def setloc(m):\n    global KYRRuCard\n    if KYRRuCard == undefined:\n        KYRRuCard = " + repr(dictionary) + "\n",
    1,
).replace(
    "    kd = '' + e[3]",
    """    kd = '' + e[3]
    if KYRRuCard[kd] != undefined:
        kd = KYRRuCard[kd]""",
).replace(
    "            rows.push([c[0], c[1], '' + c[2]])",
    """            label = '' + c[2]
            value = c[1]
            if KYRRuCard[label] != undefined:
                label = KYRRuCard[label]
            else:
                if label.substr(0, 8) == 'BOSS LV ':
                    label = 'ГЛАВАРЬ, УР. ' + label.substr(8)
            if c[0] == 'reward' and value == 'Chest':
                value = 'Сундук'
            if c[0] == 'smith' and value == 'Quartermaster':
                value = 'Интендант'
            rows.push([c[0], value, label])""",
)
for name, data in [("card-stock.bin", avm.C().stmt(original)), ("card-ru.bin", avm.compile_src(text)[:-1])]:
    Path(__file__).with_name(name).write_bytes(data)
