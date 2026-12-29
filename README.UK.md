[![deps.dev](https://img.shields.io/badge/deps.dev-insights-4c8dbc)](https://deps.dev/go/github.com%2Fgoloop%2Fjmap) [![License](https://img.shields.io/badge/license-MIT-brightgreen)](https://github.com/goloop/jmap/blob/master/LICENSE) [![Go Reference](https://img.shields.io/badge/godoc-reference-blue)](https://pkg.go.dev/github.com/goloop/jmap) [![Stay with Ukraine](https://img.shields.io/static/v1?label=Stay%20with&message=Ukraine%20%E2%99%A5&color=ffD700&labelColor=0057B8&style=flat)](https://u24.gov.ua/)

# jmap

`jmap` обробляє пакетні виклики JSON Meta Application Protocol та посилання на попередні результати.

## Можливості

- Перевірка розміру та структури до початку виконання.
- Незалежні помилки методів.
- Посилання JSON Pointer з обходом масивів.
- Розбір обмежених фільтрів AND, OR і NOT з типізованими умовами.
- Перевірка порядку сортування й доступ до додаткових параметрів порівняння.
- Вибір діапазонів, контрольні суми й перевірка джерел для завантаження за RFC 9404.
- Core/echo та функція обробки прикладних методів.
- Запити push через HTTPS з TTL та шифруванням за RFC 8291 за наявності ключів.

## Встановлення

```sh
go get github.com/goloop/jmap
```

```go
import "github.com/goloop/jmap"
```

Потрібен Go 1.24 або новіший. Пакет використовує лише стандартну бібліотеку.

## Швидкий старт

```go
package main

import (
    "context"
    "fmt"
    "strings"

    "github.com/goloop/jmap"
)

func main() {
    d := jmap.Dispatcher{MaxCalls: 8}
    r := strings.NewReader(`{"using":["urn:ietf:params:jmap:core"],"methodCalls":[["Core/echo",{"a":1},"1"]]}`)
    response, problem := d.Process(context.Background(), r, "s1")
    if problem != nil {
        panic(problem.Type)
    }
    fmt.Println(response.Responses[0][0])
}
```

## Документація

- [DOC.md](DOC.md) / [DOC.UK.md](DOC.UK.md)
- [pkg.go.dev/github.com/goloop/jmap](https://pkg.go.dev/github.com/goloop/jmap)
- [CHANGELOG.md](CHANGELOG.md)

## Як долучитися

Перед змінами перевірте `go test -race ./...`, `go vet ./...` та `gofmt -l .`.

## Ліцензія

MIT - [LICENSE](LICENSE).

## Реліз v1.0.1

Конверт запиту читається суворо, базова можливість core більше не обов'язкова, посилання на результати обчислюються швидше.
