# Rama `lean`: Zero delgado

Esta rama parte de la versión publicada `v0.14.0` de Zero y le añade un modo delgado para modelos locales, más cuatro arreglos. El objetivo es gastar menos tokens y menos tiempo por tarea sin perder lo que el harness hace cumplir: permisos, sandbox, protección de sobrescritura y tope de turnos.

Este documento es el punto de entrada para quien continúe el trabajo. La sección 6 lista lo que queda abierto.

**Regla de este fork:** no abrir pull requests, issues ni comentarios en el proyecto original salvo que el dueño del fork lo pida de forma explícita. Los cambios se suben solo a este repositorio.

## 1. Qué cambia

| Cambio | Dónde | Aplica |
|---|---|---|
| Opción `--lean` en `zero exec` (también `ZERO_LEAN=1`): prompt base y política de confirmación compactos | `internal/agent/lean.go`, `system_prompt_lean.md`, `confirmation_policy_lean.md`, `system_prompt.go` | Solo con `--lean` |
| 6 herramientas por defecto en lean: `read_file`, `write_file`, `edit_file`, `exec_command`, `write_stdin`, `view_image`. `--enabled-tools` cambia la lista | `internal/agent/lean.go`, `internal/cli/exec.go` | Solo con `--lean` |
| Esquemas compactos de `exec_command` y `write_stdin`; conservan `sandbox_permissions`, `additional_permissions`, `justification` y `prefix_rule` | `internal/agent/lean.go`, `loop.go` | Solo con `--lean` |
| No se envían bloques vacíos: semilla de workspace, mapa de repo sin archivos, `<specialists>` si `Task` no está visible | `internal/agent/system_prompt.go` | Solo con `--lean` |
| Sin servidores MCP de fábrica en lean (ver sección 2) | `internal/cli/exec.go` | Solo con `--lean` |
| `python3 - <<'EOF'`, `psql <<<'...'`, `node < script.js` ya no se bloquean como comandos interactivos. `python3` a secas, editores y paginadores siguen bloqueados | `internal/sandbox/analyzer.go`, `safe_command.go` | Siempre |
| `update_plan` acepta identificadores numéricos | `internal/tools/update_plan.go` | Siempre |
| Un endpoint personalizado ya no descarga el índice de `models.dev` en cada arranque | `internal/providermodelcatalog/remote.go` | Siempre |
| Se lee `max_model_len`, el campo con que vLLM reporta la ventana de contexto | `internal/providermodeldiscovery/discovery.go` | Siempre |

Tamaños medidos con un modelo local: el texto de sistema pasa de unos 17 500 caracteres a unos 2 700, y el primer prompt completo de unos 9 650 tokens a unos 2 080.

Lo que **no** se tocó: permisos por nivel de autonomía, sandbox, protección de sobrescritura de `write_file`, detección de archivo cambiado en `edit_file` y tope de turnos. Un `SystemPrompt` explícito sigue teniendo prioridad sobre el núcleo lean.

## 2. Conexiones a internet

Zero de serie abre dos conexiones externas al arrancar un `exec`, aunque el modelo sea local:

- **`mcp.exa.ai`**: el servidor MCP de Exa (búsqueda web) viene activado de fábrica.
- **`models.dev`**: con un proveedor personalizado, Zero descargaba el índice completo para buscar la ventana de contexto de un proveedor que no puede estar ahí.

En esta rama:

| Modo | Exa | `models.dev` (endpoint personalizado) |
|---|---|---|
| `zero exec --lean` | No se conecta | No se descarga |
| `zero exec --lean --enabled-tools ...` sin herramientas de Exa | No se conecta | No se descarga |
| `zero exec --lean --enabled-tools ...,mcp_exa_web_search_exa` | **Se conecta**: se pidió por nombre | No se descarga |
| `zero exec` sin `--lean` | **Se conecta**, igual que el original | No se descarga |
| Interfaz interactiva (`zero`) | **Se conecta**, igual que el original | Sin revisar |

En lean se descartan los servidores MCP de fábrica que el usuario no configuró, salvo que `--enabled-tools` nombre una de sus herramientas (`mcp_<servidor>_...`). Los servidores que el usuario escribió en su configuración se respetan cuando pasa su propia lista en `--enabled-tools`. Con la lista por defecto de lean no se arranca ningún servidor MCP, porque ninguna de sus herramientas sería visible.

`zero mcp enable exa` no sirve para esto: como Exa ya viene activado, el comando no escribe nada en la configuración y el servidor sigue contando como "de fábrica sin configurar".

### Búsqueda web cuando se necesite

La búsqueda web se activa por corrida, nombrando las herramientas de Exa:

```bash
zero exec --lean --auto high \
  --enabled-tools read_file,write_file,edit_file,exec_command,write_stdin,view_image,mcp_exa_web_search_exa,mcp_exa_web_fetch_exa \
  "<tarea que requiere buscar en la web>"
```

En esa corrida Zero se conecta a `mcp.exa.ai` y las consultas que redacta el modelo salen hacia Exa. La siguiente corrida sin esas herramientas vuelve a no conectarse. Probado: el modelo buscó, obtuvo resultados y respondió con la fuente.

Para cortar Exa también fuera de lean, hoy hay que hacerlo por configuración, una vez por perfil:

```bash
zero mcp disable exa
```

Sigue existiendo un refresco en segundo plano del catálogo de precios de `models.dev` para proveedores catalogados. Se apaga con `ZERO_DISABLE_MODELS_FETCH=1`.

## 3. Compilar

Requiere Go; el propio `go` descarga el toolchain 1.26.11 que pide `go.mod`. No necesita compilador de C.

```bash
# Linux o macOS
go build -ldflags "-X github.com/Twigpine/zero/internal/cli.version=0.14.0-lean.4" -o zero ./cmd/zero
```

```powershell
# Windows (PowerShell)
go build -ldflags "-X github.com/Twigpine/zero/internal/cli.version=0.14.0-lean.4" -o zero.exe ./cmd/zero
go build -o zero-windows-command-runner.exe ./cmd/zero-windows-command-runner
go build -o zero-windows-sandbox-setup.exe ./cmd/zero-windows-sandbox-setup
```

Los dos auxiliares de Windows van en la misma carpeta que `zero.exe`. También se puede compilar para Windows desde Linux con `CGO_ENABLED=0 GOOS=windows GOARCH=amd64`.

## 4. Usar

```bash
zero exec --lean --auto high -C <carpeta> "<tarea>"
```

- `--auto low | medium | high` fija el nivel de autonomía, igual que en el original. Con `low`, los comandos de shell quedan denegados en `exec`.
- `--max-turns <n>` fija el tope de turnos.
- `--enabled-tools a,b,c` sustituye la lista de 6 herramientas.
- `XDG_CONFIG_HOME` y `XDG_DATA_HOME` permiten usar un perfil aislado sin tocar la configuración global.

`--lean` solo existe en `zero exec`.

## 5. Qué se midió

Suite de 6 tareas agénticas (Excel, dashboard y serie de tiempo, en Python y en R), modelo `qwen4-35b-a3b` servido con vLLM, razonamiento por defecto del servidor, `--auto high --max-turns 25`, sandbox desactivado por configuración. Cada fila es de 5 repeticiones intercaladas salvo que se indique.

| Configuración | Aciertos | Suite media | Turnos por tarea | Tokens de prompt por tarea |
|---|---|---|---|---|
| Zero 0.14.0 de serie | 30/30 | 94,0 s | 10,0 | 113 719 |
| Zero 0.14.0 con solo `--enabled-tools` de 6 herramientas | 29/30 | 131,1 s | 10,3 | 89 154 |
| Esta rama con `--lean` (dos corridas, 60 tareas) | 60/60 | 67,7 s y 69,7 s | 8,1 | 29 500 |
| Harness PI 1.9.0 como referencia (mismas dos corridas) | 60/60 | 55,3 s y 45,9 s | 6,8 | 18 700 |

- Recortar solo la lista de herramientas, sin tocar el prompt, no mejora.
- La rama reduce un tercio el tiempo y a la cuarta parte los tokens frente al Zero de serie.
- La diferencia que queda con PI es de turnos: el modelo da más vueltas con Zero.
- El tiempo de arranque hasta la primera petición bajó de 1,4 s a 0,06 s.
- Las mediciones son de la versión `lean.2`. Los cambios de `lean.3` y `lean.4` (sección 2, lean con `--enabled-tools`) no alteran la ruta medida.

Comprobado en vivo con `--lean`: con `--auto low` se deniegan las llamadas de shell; `write_file` rechaza sobrescribir un archivo existente sin `overwrite`; `python3` sin argumentos sigue bloqueado; con la configuración de fábrica el sandbox sigue en modo `enforce`.

Pruebas: pasan las suites de `agent`, `sandbox`, `tools`, `config`, `providermodelcatalog` y `providermodeldiscovery`, con cinco archivos de prueba nuevos. Tres pruebas fallan igual en el `v0.14.0` sin modificar y no son regresiones de esta rama:

- `internal/cli`: `TestRunDoctorFormatsRedactedProviderDiagnostics` y `TestRunDoctorConnectivityProbesProvider`.
- `internal/tui`: `TestRelativeAgeFormatsLastActivity` (depende de la fecha del día).

## 6. Abierto

Nada de esto está hecho. Está ordenado por valor para un despliegue interno sin salida a internet.

1. **Exa desactivado de fábrica también fuera de lean.** El cambio de código es corto: en `internal/config/mcp_defaults.go`, dar a `exa` los campos `Disabled: true` y `disabledSet: true`, como ya tiene `aimlapi`. Se probó y compila, pero no se subió porque el proyecto tiene un mecanismo completo alrededor de "servidor de fábrica activado y sin configurar" (arranque diferido, avisos, migración desde `firecrawl`) y 11 pruebas lo ejercitan con Exa:
   - `internal/config`: `TestResolveMCPSeedsEnabledExaDefault`, `TestResolveMCPLegacyDefaultLeftEnabledDoesNotDisableSuccessor`, `TestResolveMCPSeedsDisabledAIMLAPIDefault`.
   - `internal/mcp`: `TestNormalizeConfigFlagsUnconfiguredDefault`, `TestNormalizeConfigStartsExaWithoutLegacyDisable`, `TestNormalizeConfigResolvesPartialRetiredDefaultEntry`, `TestRegisterToolsFlagsUnconfiguredDefaultOnSkip`.
   - `internal/cli`: `TestRunNoArgsPaintsBeforeOptionalDefaultMCPIsReady`, `TestRunMCPDisableSeededExaDefault`, `TestSplitMCPStartupConfigDefersOnlyUnconfiguredDefaults`.
   - `internal/zerocommands`: `TestNewBackendDoctorReportPassesShippedDefaults`.

   Varias solo necesitan invertir la expectativa; las que prueban el arranque diferido necesitan un servidor de fábrica activado de prueba. Hay que decidir además qué pasa con quien ya tenía Exa en uso sin haberlo configurado.
2. **Interfaz interactiva.** `--lean` no existe fuera de `zero exec`, y no se revisó qué conexiones abre la interfaz al arrancar.
3. **Windows sin probar en ejecución.** Compila para `windows/amd64` y `windows/arm64`, pero no se ha corrido. El sandbox de Windows es un mecanismo distinto (permisos de archivos y los dos auxiliares) y hay que probarlo antes de repartirlo.
4. **Sandbox activo sin medir.** Las mediciones se hicieron con el sandbox desactivado porque en la máquina de pruebas `bwrap` no puede crear espacios de nombres (restricción de AppArmor en Ubuntu). Falta medir lean con el sandbox funcionando.
5. **Por qué Zero necesita más turnos que PI.** 8,1 contra 6,8 por tarea. Candidatos sin confirmar: el formato de salida de `exec_command`, el texto de las herramientas de archivos, y que el modelo reescribe scripts que ya funcionaban (una tarea agotó así los 25 turnos con el entregable ya correcto).
6. **Esfuerzo de razonamiento y tope de turnos.** No se exploraron; se dejaron fijos para comparar en igualdad.
7. **Ponerse al día con el original.** La rama parte de `v0.14.0`; la rama `main` del original ya tiene commits posteriores.
8. **Binarios publicados.** No hay release en este fork; hoy se compila desde el código.
9. **Las tres pruebas que ya fallaban** en `v0.14.0` (sección 5) siguen sin arreglar.
