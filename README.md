[![deps.dev](https://img.shields.io/badge/deps.dev-insights-4c8dbc)](https://deps.dev/go/github.com%2Fgoloop%2Fjmap) [![License](https://img.shields.io/badge/license-MIT-brightgreen)](https://github.com/goloop/jmap/blob/master/LICENSE) [![Go Reference](https://img.shields.io/badge/godoc-reference-blue)](https://pkg.go.dev/github.com/goloop/jmap) [![Stay with Ukraine](https://img.shields.io/static/v1?label=Stay%20with&message=Ukraine%20%E2%99%A5&color=ffD700&labelColor=0057B8&style=flat)](https://u24.gov.ua/)

# jmap

`jmap` dispatches JSON Meta Application Protocol method calls with ordered responses, creation IDs and result references.

## Features

- **Request limits** before any method is called.
- **Method errors** that leave the rest of the batch available.
- **Result references** with JSON Pointer, array traversal and flattening.
- **Query filters** with bounded AND, OR and NOT trees and typed conditions.
- **Sorting** with validated comparator lists and type-specific arguments.
- **Blobs** with range selection, digest properties and validated RFC 9404 upload sources.
- **Core/echo** and an application callback for registered capabilities.
- **Push requests** with HTTPS, TTL and optional RFC 8291 encryption.

## Installation

```sh
go get github.com/goloop/jmap
```

```go
import "github.com/goloop/jmap"
```

Requires Go 1.24 or newer. The package has no third-party dependencies.

## Quick start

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

## Documentation

- [DOC.md](DOC.md) / [DOC.UK.md](DOC.UK.md)
- [pkg.go.dev/github.com/goloop/jmap](https://pkg.go.dev/github.com/goloop/jmap)
- [CHANGELOG.md](CHANGELOG.md)

## Contributing

Before submitting a change, run `go test -race ./...`, `go vet ./...` and `gofmt -l .`.

## License

MIT - [LICENSE](LICENSE).

## Release v1.0.1

Reads the request envelope strictly, no longer demands the core capability and resolves result references faster.
