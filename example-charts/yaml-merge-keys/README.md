# yaml-merge-keys

![Version: 0.1.0](https://img.shields.io/badge/Version-0.1.0-informational?style=flat-square)

Local keys override merged keys. Earlier anchors win in a merge list.

## Values

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| fallback | object | `{"metrics":true,"port":9090}` | Fallback listener using only the extra defaults. |
| fallback.metrics | bool | `true` | Enable metrics. |
| fallback.port | int | `9090` | Fallback HTTP port. |
| internal | object | `{"metrics":true,"port":8080,"replicas":1}` | Internal listener with extra settings and a local replica count. |
| internal.metrics | bool | `true` | Enable metrics. |
| internal.port | int | `8080` | HTTP port. |
| internal.replicas | int | `1` | Number of internal replicas. |
| public | object | `{"port":8080,"replicas":2}` | Public listener using the base defaults. |
| public.port | int | `8080` | HTTP port. |
| public.replicas | int | `2` | Number of replicas. |
