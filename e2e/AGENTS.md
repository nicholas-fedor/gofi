# End-to-End Tests

`task e2e` builds gofi once with the `e2e` tag and drives it in a pseudo-terminal.

| Directory                                   | Contains                             | `e2e` tag |
|---------------------------------------------|--------------------------------------|-----------|
| `terminal`, `harness`, `setup`, and `suite` | The code that builds and drives gofi | Yes       |
| `tests/<feature>`                           | The tests of one feature             | Yes       |
| `fake/<service>test`                        | A fake of one outside service        | No        |
| `fixture`                                   | Test media                           | No        |

- Each package in `tests` has a `main_test.go` that calls `suite.Main`.
- Unit tests can import `fake` and `fixture`. Production code never imports anything from `e2e`.
- gofi reads the test overrides through `internal/e2eenv`. Only `internal/app` and `internal/cli` import it. No other package in `internal` uses the `e2e` tag.
- A release build ignores the `GOFI_E2E_*` variables.
- The tests play through a null output.
