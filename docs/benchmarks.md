[← GoOrb](../README.ru.md) · [Руководство](guide.md)

# Как измеряли производительность

19 декабря 2026 года · Windows 10 x64, сборка 19044 · AMD Ryzen 7 7800X3D · Go 1.27.5, CGO отключён · Node.js 24.14.1, Vitest 4.1.11. Во время проверки был запущен клиент PoE 2.

## Локальный разбор предмета

Сравнили [GoOrb `item.Parse`](../internal/item/parse.go) и [EE2 `parseClipboard` из ревизии a025aeb](https://github.com/Kvan7/Exiled-Exchange-2/blob/a025aebee21c7cda8076186806df482bba791204/renderer/src/parser/Parser.ts). Обе функции получили одинаковый текст из файла, загруженного в память. Каждый результат в таблице — среднее время операции за 20 000 вызовов в наносекундах. Для итогового сравнения взята медиана пяти серий.

| Текст | Парсер | 1 | 2 | 3 | 4 | 5 | Медиана |
|---|---|---:|---:|---:|---:|---:|---:|
| [Кольцо EN](../internal/item/example.txt) | GoOrb | 22 983 | 22 536 | 22 988 | 21 135 | 21 505 | **22 536** |
| Кольцо EN | EE2 | 54 030 | 51 919 | 52 294 | 56 319 | 55 423 | 54 030 |
| [Меч RU](../internal/item/testdata/sword-ru.txt) | GoOrb | 42 197 | 40 267 | 41 473 | 45 164 | 42 350 | **42 197** |
| Меч RU | EE2 | 80 236 | 79 851 | 81 671 | 76 882 | 78 551 | 79 851 |

На мече обе функции выделили пять свойств. На кольце GoOrb вернул шесть элементов `Mods`, а EE2 — пять элементов `statsByType`. В последнем списке отсутствует собственное сопротивление огню. Модели данных и объём работы различаются. Результат двух примеров нельзя переносить на все предметы.

В Go перед каждой серией выполнялись 3 000 прогревочных разборов вне таймера. В EE2 прогрев выполнялся один раз на предмет перед пятью сериями. Использовалась штатная тестовая среда EE2 с локальными справочниками. В тесте отключено накопление `performance.mark`, чтобы миллионы отладочных отметок в Node.js не замедляли EE2.

Отношение медиан EE2 к GoOrb составляет **2,40** и **1,89**. В абсолютных величинах разница равна **31,5 и 37,7 мкс**. Это тест функций на Go и Node.js. Он не измеряет реакцию готового Electron-приложения или время получения лотов.

<details>
<summary><strong>Как повторить сравнение</strong></summary>

В корне GoOrb запустите [бенчмарк парсера](../internal/item/parse_test.go).

```powershell
$env:CGO_ENABLED = '0'
go test -run '^$' -bench '^BenchmarkParse$' -benchtime=20000x -benchmem -count=5 ./internal/item
```

Распакуйте [исходники EE2](https://github.com/Kvan7/Exiled-Exchange-2/archive/a025aebee21c7cda8076186806df482bba791204.zip) в отдельную папку. Скопируйте `internal/item/example.txt` и `internal/item/testdata/sword-ru.txt` в её каталог `renderer`. Сохраните следующий файл как `renderer/specs/Parser/goorb.test.ts`.

```ts
import { readFileSync } from "node:fs"
import { it, expect, vi, afterEach } from "vitest"
import { setupTests } from "@specs/vitest.setup"
import { init } from "@/assets/data"
import { parseClipboard } from "@/parser"

afterEach(() => vi.unstubAllGlobals())

for (const [lang, file, base] of [
  ["en", "example.txt", "Ruby Ring"],
  ["ru", "sword-ru.txt", "Святой длинный меч"],
] as const) {
  it(file, async () => {
    setupTests({ language: lang })
    await init(lang)
    const text = readFileSync(file, "utf8")
    // Avoid retaining millions of timing marks in Node during the loop.
    vi.stubGlobal("performance", { now: performance.now.bind(performance), mark() {} })
    const item = parseClipboard(text)._unsafeUnwrap()
    expect(item.baseType).toBe(base)
    expect(item.statsByType).toHaveLength(5)

    function run(count: number) {
      const start = performance.now()
      for (let i = 0; i < count; i++) {
        if (parseClipboard(text).isErr()) throw Error("parse failed")
      }
      return Math.round((performance.now() - start) * 1e6 / count)
    }
    run(3000)
    console.log(file, "ns/op", Array.from({ length: 5 }, () => run(20000)))
  }, 60000)
}
```

Запустите из `renderer` в отдельной копии EE2. Команда `npm ci` заменяет локальный каталог зависимостей.

```powershell
npm ci --ignore-scripts --no-audit --no-fund
node node_modules/vitest/vitest.mjs run --reporter=verbose --silent=false specs/Parser/goorb.test.ts
```

</details>

## Размер файлов

| Программа | Что считали | Байт | МиБ |
|---|---|---:|---:|
| GoOrb | Самодостаточный `GoOrb.exe` | 11 189 760 | 10,67 |
| Exiled Exchange 2, версия файла 1.0.104 | 130 файлов установленной программы, включая Electron | 413 112 389 | 393,97 |

Учитывались логические размеры файлов. Исключены деинсталлятор EE2, пользовательские настройки, кеши, исходники и архивы загрузки. В GoOrb встроены значок приложения, иконки валют, оба шрифта, справочники и уведомления о лицензиях. Разница составляет **383,30 МиБ**. Набор функций и поддерживаемых языков у приложений разный.

```powershell
(Get-Item -LiteralPath .\GoOrb.exe).Length
$ee = Read-Host "Путь к папке установленного Exiled Exchange 2"
Get-ChildItem -LiteralPath $ee -Recurse -File -Force |
    Where-Object Name -ne 'Uninstall Exiled Exchange 2.exe' |
    Measure-Object Length -Sum
```

## Окно и ресурсы GoOrb

| Измерение | Результат |
|---|---:|
| Разбор кольца, подготовка фильтров и URL, медиана 5 серий | 37,27 мкс |
| Первый показ кольца после создания окна, 96 DPI | 72,25 мс |
| 60 повторных показов, медиана | 6,52 мс |
| 60 повторных показов, p95 | 8,03 мс |
| GDI-объекты до и после повторов | 25 → 25 |
| Запуск EXE до записи `ready`, один запуск | 259,39 мс |
| Рабочий набор отдельного процесса после 20 с простоя | 27,70 МиБ |

[Тест окна](../internal/desktop/native_windows_test.go) измеряет вызов `present` с готовым текстом до возврата из `UpdateWindow`. Не входят нажатие клавиш, копирование, композиция DWM, физический кадр и сеть. Медиана в этом тесте — верхний из двух центральных результатов. [Тест процесса](../internal/desktop/process_windows_test.go) запускает копию EXE в отдельном каталоге с временным профилем. Счётчик `GetProcessTimes` за 20 секунд не показал прироста. Точность счётчика ограничена.

Сопоставимых тестов рендера, потребления памяти и старта EE2 в этом замере нет.

<a name="development"></a>
## Сборка и тестирование

На Windows x64 требуется Go 1.27.5 или новее. Внешние модули — `golang.org/x/sys` и `golang.org/x/oauth2`. Запускайте команды из корня проекта.

Для повседневной разработки запустите `.\dev.ps1 run` для сборки и перезапуска, `.\dev.ps1 check` для проверок или `.\dev.ps1 package` для сборки архива. Команда `.\dev.ps1 release -All -DryRun` покажет следующую версию и файлы без отправки на GitHub. [Все команды и публикация релизов](development.md#push-or-release).

```powershell
$env:CGO_ENABLED = '0'
go mod download
go test -count=1 ./...
go vet ./...
go build -buildvcs=false -trimpath -ldflags "-s -w -H=windowsgui" -o GoOrb.exe .
go test -run '^$' -bench '^BenchmarkLocalSearch$' -benchmem -count=5 ./internal/desktop
```

Интерактивная проверка ненадолго показывает панель и занимает около 22 секунд. Оставьте мышь неподвижной и не нажимайте горячие клавиши во время замера.

```powershell
$env:GOORB_UI_TEST = '1'
try {
    go test -buildvcs=false -run '^Test(NativeOverlay|ReleaseIdle)$' -count=1 -v ./internal/desktop
} finally {
    Remove-Item Env:GOORB_UI_TEST
}
```

### Дополнительные проверки

- Для `go test -race ./...` включите `CGO_ENABLED=1` и укажите в `CC` совместимый MinGW-w64 или LLVM-MinGW.
- Для проверки сети установите `GOORB_MARKET_TEST=1` на время `go test ./internal/market -run TestLiveScout -count=1 -v`. Тест обращается к PoE2Scout.
- Для профиля CPU используйте `go test ./internal/item -run '^$' -bench BenchmarkParse -cpuprofile parse.prof -o item.test.exe`, затем `go tool pprof -top item.test.exe parse.prof`.

### Обновление встроенных ресурсов

- **Уникальные самоцветы.** Сохраните ответы [EN](https://www.pathofexile.com/api/trade2/data/stats) и [RU](https://ru.pathofexile.com/api/trade2/data/stats) в `en.json` и `ru.json`. Обновите [варианты свойств](../internal/item/jewel-options.tsv) командой `go run ./tools jewels en.json ru.json` и проверьте их через `go test ./internal/item ./internal/trade -run 'Jewel|PaleSovereign'`.
- **Значок.** [Скрипт PowerShell](../tools/build-icon.ps1) создаёт ICO и `internal/desktop/icon_windows_amd64.syso` из [исходного PNG](../internal/desktop/assets/goorb.png). Выполните `.\tools\build-icon.ps1` после смены картинки. Генератор `rsrc` нужен только для этой операции.
- **Справочники EN и RU.** [Генератор](../tools/catalog.go) читает [данные EE2](https://github.com/Kvan7/Exiled-Exchange-2/tree/a025aebee21c7cda8076186806df482bba791204/renderer/public/data) и [лицензию MIT](../internal/item/EE2-LICENSE.txt). Из корня GoOrb запустите `go run ./tools C:\path\to\Exiled-Exchange-2`. Проверьте изменения таблиц и повторите тесты. В текущей версии 2 531 база, 4 075 строк русского справочника и 14 030 строк свойств с учётом языка и источника.
- **Валюты.** [Справочник](../internal/market/exchange.tsv) использует английские названия и идентификаторы из Filters и Currencies/ByCategory [PoE2Scout](https://api.poe2scout.com/swagger). Для категории `currency` поле `IconUrl` указывает на PNG с `web.poecdn.com`. [Таблица иконок](../internal/desktop/currency_windows.go) сопоставляет торговые ID и английские названия с файлами в [assets/currency](../internal/desktop/assets/currency). У некоторых сфер один рисунок для нескольких рангов.
- **Шрифты.** [Montserrat Regular и SemiBold](https://github.com/JulietaUla/Montserrat/tree/555facfb2a18c72c3c0380f0d9c0f060453a9058/fonts/ttf) загружаются в память процесса. Сохраните [SIL OFL 1.1](../internal/desktop/assets/montserrat/OFL.txt) вместе с файлами шрифтов. Команда `.\GoOrb.exe -licenses` показывает встроенные лицензии данных и шрифта.
