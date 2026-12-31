# value-annotations

![Version: 0.1.0](https://img.shields.io/badge/Version-0.1.0-informational?style=flat-square)

Using comments to control types, defaults and examples in values tables.

## Values

### Advanced

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| instanceName | string |  | Override the generated instance name. |
| timeoutFactor | yaml | 1.0 | Scale the worker timeout. |

### General

| Key | Type | Default | Description | Example |
|-----|------|---------|-------------|---------|
| retries | int | `3` | Maximum number of retries. |  |
| workers | int | `nil` | Number of workers, or null to use the available CPU count. | 4 |

### Other Values

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| debug | bool | `false` | Enable verbose logging with --debug. |
| labels | object | `{"team":"platform"}` | Labels passed through to the workload. |
| listener | object | `{"host":"localhost","port":8080}` | HTTP listener settings. |
| listener.host | string | `"localhost"` | Address to bind. |
| listener.port | int | `8080` | Port to listen on. |

### Comment syntax
The following lines are preserved in an extra section.
```yaml
@schema
# Literal heading
-- Literal description
```
