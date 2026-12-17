# Rama `lean`: Zero delgado

Esta rama parte de la versión publicada `v0.14.0` de Zero y le añade un modo delgado para modelos locales, más cuatro arreglos. El objetivo es gastar menos tokens y menos tiempo por tarea sin perder lo que el harness hace cumplir: permisos, sandbox, protección de sobrescritura y tope de turnos.

Este documento es el punto de entrada para quien continúe el trabajo. **La sección 2 describe un riesgo de salida de datos a internet que toda herramienta derivada debe conocer.** La sección 6 lista lo que queda abierto.

**Regla de este fork:** no abrir pull requests, issues ni comentarios en el proyecto original salvo que el dueño del fork lo pida de forma explícita. Los cambios se suben solo a este repositorio.

## 1. Qué cambia

| Cambio | Dónde | Aplica |
|---|---|---|
| Opción `--lean` en `zero exec` y en la interfaz interactiva (también `ZERO_LEAN=1`): prompt base y política de confirmación compactos | `internal/agent/lean.go`, `system_prompt_lean.md`, `confirmation_policy_lean.md`, `system_prompt.go` | Solo con `--lean` |
| 6 herramientas por defecto en lean: `read_file`, `write_file`, `edit_file`, `exec_command`, `write_stdin`, `view_image`. `--enabled-tools` cambia la lista | `internal/agent/lean.go`, `internal/cli/exec.go` | Solo con `--lean` |
| Esquemas compactos de `exec_command` y `write_stdin`; conservan `sandbox_permissions`, `additional_permissions`, `justification` y `prefix_rule` | `internal/agent/lean.go`, `loop.go` | Solo con `--lean` |
| No se envían bloques vacíos: semilla de workspace, mapa de repo sin archivos, `<specialists>` si `Task` no está visible | `internal/agent/system_prompt.go` | Solo con `--lean` |
| Sin conexiones a internet en lean: ni servidores MCP de fábrica ni refresco de `models.dev` (ver sección 2) | `internal/cli/exec.go` | Solo con `--lean` |
| `python3 - <<'EOF'`, `psql <<<'...'`, `node < script.js` ya no se bloquean como comandos interactivos. `python3` a secas, editores y paginadores siguen bloqueados | `internal/sandbox/analyzer.go`, `safe_command.go` | Siempre |
| `update_plan` acepta identificadores numéricos | `internal/tools/update_plan.go` | Siempre |
| Un endpoint personalizado ya no descarga el índice de `models.dev` en cada arranque | `internal/providermodelcatalog/remote.go` | Siempre |
| Se lee `max_model_len`, el campo con que vLLM reporta la ventana de contexto | `internal/providermodeldiscovery/discovery.go` | Siempre |
| Interfaz interactiva en lean: contadores de tokens en palabras en la barra de estado y comando `/tokens` (sección 4.1) | `internal/tui/tokens_view.go`, `view.go`, `internal/cli/app.go` | `/tokens` siempre; la barra solo con `--lean` |
| Con el sandbox apagado, la interfaz pregunta antes de usar una herramienta en vez de denegarla siempre (sección 4.2) | `internal/agent/loop.go` | Siempre |

Tamaños medidos con un modelo local: el texto de sistema pasa de unos 17 500 caracteres a unos 2 700, y el primer prompt completo de unos 9 650 tokens a unos 2 080.

Lo que **no** se tocó: permisos por nivel de autonomía, sandbox, protección de sobrescritura de `write_file`, detección de archivo cambiado en `edit_file` y tope de turnos. Un `SystemPrompt` explícito sigue teniendo prioridad sobre el núcleo lean.

## 2. Riesgo: salida de datos a internet

**Léelo antes de construir algo encima de este fork.** Zero fue diseñado para modelos en la nube y trae de fábrica conexiones a servicios externos. Con un modelo local o interno eso es fácil de pasar por alto: el modelo corre dentro de la red, pero el harness puede salir de ella.

### 2.1 Qué sale y hacia dónde

| Destino | Cuándo ocurre | Qué viaja |
|---|---|---|
| `mcp.exa.ai` (servidor MCP de Exa, búsqueda web) | Al arrancar, cada vez que Exa está activo | El saludo del protocolo MCP y la petición de la lista de herramientas. Revela la IP de salida y que se usa Zero. No se inspeccionó el contenido: va cifrado |
| `mcp.exa.ai` | Cada vez que el modelo llama a `mcp_exa_web_search_exa` o `mcp_exa_web_fetch_exa` | **El texto de la consulta que redacta el modelo** y las URL que pide leer. El modelo redacta la consulta a partir de lo que tiene en contexto: código, nombres de archivos, datos, mensajes de error. Nada lo filtra |
| `models.dev` | En segundo plano, como mucho una vez cada 24 horas por máquina | Una petición GET sin datos del usuario; descarga un índice de unos 7 MB. Revela la IP de salida |
| `models.dev` | En el original, en cada `exec` con un endpoint personalizado. **Eliminado en esta rama** | Igual que la anterior |

El riesgo real es la segunda fila. Con la búsqueda web activa, un modelo que trabaja sobre datos internos puede copiar parte de ellos en una consulta, y con `--auto high` lo hace sin pedir permiso.

### 2.2 Qué hace esta rama

| Modo | Exa | `models.dev` |
|---|---|---|
| `zero exec --lean` | No se conecta | No se conecta |
| `zero exec --lean --enabled-tools ...` sin herramientas de Exa | No se conecta | No se conecta |
| `zero exec --lean --enabled-tools ...,mcp_exa_web_search_exa` | **Se conecta**, con aviso en la salida de error | No se conecta |
| `zero exec` sin `--lean` | **Se conecta en cada arranque**, igual que el original | **Refresco en segundo plano** cada 24 horas |
| Interfaz interactiva con `zero --lean` | No se conecta | No se conecta |
| Interfaz interactiva sin `--lean` | **Se conecta**, igual que el original | **Refresco en segundo plano** |

Comprobado con la caché vacía y traza de llamadas al sistema: un `zero exec --lean` contra un modelo local solo abre conexiones hacia el servidor del modelo. Sin `--lean`, el mismo comando abre dos conexiones a internet.

En lean se descartan los servidores MCP de fábrica que el usuario no configuró, salvo que `--enabled-tools` nombre una de sus herramientas (`mcp_<servidor>_...`). Los servidores que el usuario escribió en su configuración se respetan cuando pasa su propia lista en `--enabled-tools`. Con la lista por defecto de lean no se arranca ningún servidor MCP.

### 2.3 Reglas para herramientas derivadas

Para cualquier script, servicio o agente que invoque este binario:

1. **Invocar siempre con `--lean`** (o `ZERO_LEAN=1` en el entorno). Sin él, Zero se conecta a Exa en cada arranque. Un olvido aquí no da error: simplemente sale a internet.
2. **No añadir `mcp_exa_...` a `--enabled-tools` por defecto.** La búsqueda web es una decisión por corrida, tomada por una persona que sabe qué datos hay en el contexto.
3. **Nunca activar la búsqueda web sobre datos internos, personales o confidenciales.** No hay filtro entre el contexto del modelo y la consulta que sale.
4. **Vigilar el aviso.** Cuando lean conecta a un servidor de fábrica, escribe en la salida de error una línea que empieza con `[zero] NOTICE: lean run connects to the built-in MCP server`. Una herramienta derivada puede buscar esa línea y abortar si no la esperaba.
5. **Fuera de lean, apagar por configuración** en cada perfil: `zero mcp disable exa` y `ZERO_DISABLE_MODELS_FETCH=1` en el entorno.
6. **No confiar solo en el harness.** La garantía de que nada sale la da la red: un cortafuegos de salida o una máquina sin ruta a internet. Lo de esta rama reduce el riesgo por defecto, no sustituye ese control.
7. **Un servidor MCP propio no pasa por este filtro.** Si se configura uno en el perfil, lean lo arranca cuando el usuario pasa su lista de herramientas; revisar a dónde apunta.

`zero mcp enable exa` no reactiva Exa en lean: como Exa ya viene activado, el comando no escribe nada en la configuración y el servidor sigue contando como "de fábrica sin configurar".

### 2.4 Búsqueda web cuando se necesite

Se activa por corrida, nombrando las herramientas de Exa:

```bash
zero exec --lean --auto high \
  --enabled-tools read_file,write_file,edit_file,exec_command,write_stdin,view_image,mcp_exa_web_search_exa,mcp_exa_web_fetch_exa \
  "<tarea que requiere buscar en la web>"
```

En esa corrida Zero se conecta a `mcp.exa.ai` y las consultas del modelo salen hacia Exa. La siguiente corrida sin esas herramientas vuelve a no conectarse. Probado: el modelo buscó, obtuvo resultados y respondió con la fuente.

Con `--auto low` o `--auto medium` las herramientas de Exa están marcadas como de red y requieren permiso; no se probó en esos niveles.

## 3. Compilar

Requiere Go; el propio `go` descarga el toolchain 1.26.11 que pide `go.mod`. No necesita compilador de C.

```bash
# Linux o macOS
go build -ldflags "-X github.com/Twigpine/zero/internal/cli.version=0.14.0-lean.6" -o zero ./cmd/zero
```

```powershell
# Windows (PowerShell)
go build -ldflags "-X github.com/Twigpine/zero/internal/cli.version=0.14.0-lean.6" -o zero.exe ./cmd/zero
go build -o zero-windows-command-runner.exe ./cmd/zero-windows-command-runner
go build -o zero-windows-sandbox-setup.exe ./cmd/zero-windows-sandbox-setup
```

Los dos auxiliares de Windows van en la misma carpeta que `zero.exe`. También se puede compilar para Windows desde Linux con `CGO_ENABLED=0 GOOS=windows GOARCH=amd64`.

### 3.1 Binarios publicados

En *Releases* del fork hay paquetes listos para Linux x64 (`.tar.gz`) y Windows x64 (`.zip`), con `SHA256SUMS.txt`. Cada uno trae `zero`, sus auxiliares de sandbox, este documento y un `LEEME.txt` de inicio rápido. Se compilan con `-trimpath -ldflags "-s -w -X …cli.version=<versión>"` y `CGO_ENABLED=0`, para que no lleven rutas de la máquina donde se compilaron.

Las etiquetas no llevan `v` (por ejemplo `0.14.0-lean.6`) para no disparar el flujo de publicación del original. `zero upgrade` y `zero update --apply` buscan en el proyecto original: instalarían un Zero sin modo lean.

## 4. Usar

```bash
zero exec --lean --auto high -C <carpeta> "<tarea>"
```

- `--auto low | medium | high` fija el nivel de autonomía, igual que en el original. Con `low`, los comandos de shell quedan denegados en `exec`.
- `--max-turns <n>` fija el tope de turnos.
- `--enabled-tools a,b,c` sustituye la lista de 6 herramientas.
- `XDG_CONFIG_HOME` y `XDG_DATA_HOME` permiten usar un perfil aislado sin tocar la configuración global.

### 4.1 Interfaz interactiva

```bash
zero --lean
```

Abre la interfaz de pantalla completa en modo lean. Pensada para quien no es experto:

- **Barra de estado en palabras.** Abajo a la derecha: `context 3K of 262.1K (1%) │ session 8.9K tokens`. *context* es lo que lleva el siguiente mensaje (crece con la conversación); *session* es todo lo enviado y recibido hasta ahora. El color pasa a ámbar al 75 % y a rojo al 90 %.
- **`/tokens`.** Muestra las cifras exactas (peticiones, enviados, recibidos, total), cuán lleno está el contexto y qué hacer: `/compact` resume la conversación y libera espacio, `/new` empieza una nueva. Existe también sin `--lean`.
- **Ventana de contexto real.** Para un modelo que el catálogo no conoce, se le pregunta una vez al propio servidor (2 s como máximo). Sin eso la barra no podía mostrar porcentaje.
- **Pregunta antes de actuar.** Arranca en modo `ask`: antes de escribir un archivo o ejecutar un comando muestra un diálogo. Enter aprueba, `d` rechaza, Shift+Tab cambia a aprobación automática.
- **8 herramientas en vez de 6.** A las del modo lean se suman `request_permissions` y `ask_user`, las dos que llegan a la persona. El primer mensaje pesa unos 2 900 tokens, frente a unos 10 000 de la interfaz sin `--lean`.

Probado manejando la interfaz desde una pseudo-terminal: arranque, mensaje, `/tokens`, y una tarea que crea y ejecuta un archivo aprobando los dos diálogos.

### 4.2 Sandbox apagado e interfaz

En el original, con `"sandbox": {"enabled": false}` la interfaz en modo `ask` denegaba toda herramienta de escritura o shell sin preguntar: el sandbox apagado responde "permitido" sin autorizar nada, la interfaz entendía que no hacía falta preguntar, y el registro de herramientas rechazaba la llamada por falta de permiso. Ni siquiera conceder permisos con `request_permissions` lo destrababa. La única salida era `--skip-permissions-unsafe`.

Esta rama lo corrige: con el sandbox apagado decide el permiso propio de la herramienta, así que la interfaz pregunta. No relaja nada: lo que antes se denegaba siempre ahora requiere la aprobación explícita de la persona. `zero exec --auto low` sigue denegando, porque ahí no hay a quién preguntar (comprobado).

### 4.3 Lean por ACP, para programas que manejan a Zero

`zero acp --lean` sirve el mismo modo recortado por el protocolo ACP (JSON-RPC por
la entrada y salida estándar), que es como una interfaz gráfica maneja al agente.
Lo usa [RunExecAi](https://github.com/abxda/runexecai). Cinco añadidos:

- `zero acp --lean [--enabled-tools a,b]`. Con `--lean`, los servidores MCP de
  fábrica (Exa) no se arrancan salvo que sus herramientas se pidan por nombre en
  `--enabled-tools`. Sin esa lista, la sesión no tiene con qué salir a internet.
- Notificación `_zero/usage` tras cada consulta al modelo, con `promptTokens`,
  `completionTokens`, `totalTokens` y `reasoningTokens`. ACP no tiene un mensaje
  para esto y sin él una interfaz no puede mostrar el gasto.
- Cada `tool_call` y cada `session/request_permission` llevan en `_meta` la clave
  `github.com/Twigpine/zero/toolName` con el nombre real de la herramienta. El
  campo `kind` de ACP es demasiado grueso para decidir permisos: una búsqueda web
  y una herramienta cualquiera llegan ambas como `other`.
- `zero acp --always-ask`: toda escritura y todo comando se consultan al cliente,
  también los que el sandbox dejaría pasar sin preguntar. Es para un cliente que
  lleva su propia política de permisos (niveles de autonomía, reglas, historial)
  y necesita ver cada acción. Solo añade preguntas: el sandbox sigue envolviendo
  y bloqueando igual.
- Variable `ZERO_CONFIG_HOME`: carpeta de configuración en cualquier sistema. En
  Windows y macOS no había forma de mover `config.json` fuera del perfil del
  usuario, y una copia portable necesita llevarlo consigo.

Aviso para quien lo integre: por ACP, cada búsqueda web llega al cliente como
una petición de permiso con la consulta en `rawInput.query`. El cliente es quien
decide; si responde «permitir» sin enseñarla, la consulta sale de la red sin que
nadie la haya visto (sección 2).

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
- Las mediciones son de la versión `lean.2`. Los cambios posteriores (sección 2) solo afectan a las conexiones externas, no a la ruta medida.

Comprobado en vivo con `--lean`: con `--auto low` se deniegan las llamadas de shell; `write_file` rechaza sobrescribir un archivo existente sin `overwrite`; `python3` sin argumentos sigue bloqueado; con la configuración de fábrica el sandbox sigue en modo `enforce`.

Pruebas: pasan las suites de `agent`, `sandbox`, `tools`, `config`, `providermodelcatalog` y `providermodeldiscovery`, con ocho archivos de prueba nuevos. Tres pruebas fallan igual en el `v0.14.0` sin modificar y no son regresiones de esta rama:

- `internal/cli`: `TestRunDoctorFormatsRedactedProviderDiagnostics` y `TestRunDoctorConnectivityProbesProvider`.
- `internal/tui`: `TestRelativeAgeFormatsLastActivity` (depende de la fecha del día).

### Pruebas de escritorio para 0.14.0-lean.9

En Windows de escritorio, PowerShell 5.1 falló al iniciar CLR (80070005). No se confirmó la causa del error de BCrypt de PowerShell 7. Con ZERO_WINDOWS_SHELL=cmd y temporales dentro de la carpeta de trabajo, cmd arranca. El proceso de prueba pudo escribir dentro, recibió una denegación fuera y pudo abrir una conexión a 127.0.0.1.

El gestor valida la identidad de red del marcador y el auxiliar aplica las listas de acceso de cada proyecto por separado. El modo estricto sigue exigiendo preparación válida. No se probaron filtros elevados en este equipo. Para compartir el marcador, la preparación y los comandos deben usar el mismo ZERO_WINDOWS_SANDBOX_HOME.

Se quitó el SID de inicio de sesión de la lista restringida y se usó una capacidad para los objetos creados con la lista predeterminada. MSYS fija permisos explícitos, por lo que esa lista no resuelve su problema. Con ZERO_TEST_RUNTIME y ZERO_WINDOWS_COMMAND_RUNNER_EXE, TestPortableCommands comprobó que arrancan cmd, Go y GCC. Python, R y Git terminaron con 0xc0000142. Con la lista anterior R sí arrancaba y Git fallaba al abrir /dev/null. Esta rama sigue en pruebas.

### 5.1 Prueba del release en Linux y Windows

`scripts/lean-smoke/` ejecuta un binario de punta a punta contra un modelo simulado en `127.0.0.1`: configura el proveedor, corre `zero exec --lean`, crea un archivo con `write_file`, ejecuta un `echo` por la shell del sistema y revisa el tamaño del prompt y la lista de herramientas enviados. No necesita modelo ni red. El flujo `lean-smoke` descarga el release, verifica la suma y corre esa prueba en `ubuntu-latest` y `windows-latest`; además compila `v0.14.0` sin modificar y le pasa la misma prueba, para distinguir lo que cambió esta rama de lo que ya hacía el original.

| Sistema | Sandbox de fábrica | Tras `zero sandbox setup` | Sandbox apagado |
|---|---|---|---|
| Linux (Ubuntu de GitHub Actions) | Archivos y shell bien | No aplica | Archivos y shell bien |
| Windows (Windows Server de GitHub Actions) | Archivos bien; **la shell falla** | Archivos bien; **la shell falla** | Archivos y shell bien |
| Windows, `v0.14.0` sin modificar | Igual: la shell falla | Igual: la shell falla | Archivos y shell bien |

En Windows, con el sandbox de fábrica, PowerShell 7 no llega a arrancar (`Unable to load DLL 'BCrypt.dll'`); tras `zero sandbox setup` el auxiliar responde `windows sandbox setup is out of date: permission roots or deny lists changed`. Las dos cosas pasan igual en el original, así que no las introdujo esta rama. Ese equipo de pruebas trae PowerShell 7; un Windows de escritorio con solo PowerShell 5.1 no se probó.

**Recomendación para Windows hoy:** poner `"sandbox": {"enabled": false}` en el `config.json` de Zero. Sin sandbox, la protección que queda es la aprobación: en la interfaz, dejar el modo `ask`; en `zero exec`, no usar `--auto high` sobre carpetas con datos que no se puedan perder.

Aparte, el release descargado se probó contra un modelo real en Linux (tarea completa, interfaz, cero conexiones externas con la caché vacía) y, con Wine, el `.exe` creó y leyó un archivo contra el mismo modelo.

## 6. Abierto

Nada de esto está hecho. Está ordenado por valor para un despliegue interno sin salida a internet.

1. **Exa desactivado de fábrica también fuera de lean.** El cambio de código es corto: en `internal/config/mcp_defaults.go`, dar a `exa` los campos `Disabled: true` y `disabledSet: true`, como ya tiene `aimlapi`. Se probó y compila, pero no se subió porque el proyecto tiene un mecanismo completo alrededor de "servidor de fábrica activado y sin configurar" (arranque diferido, avisos, migración desde `firecrawl`) y 11 pruebas lo ejercitan con Exa:
   - `internal/config`: `TestResolveMCPSeedsEnabledExaDefault`, `TestResolveMCPLegacyDefaultLeftEnabledDoesNotDisableSuccessor`, `TestResolveMCPSeedsDisabledAIMLAPIDefault`.
   - `internal/mcp`: `TestNormalizeConfigFlagsUnconfiguredDefault`, `TestNormalizeConfigStartsExaWithoutLegacyDisable`, `TestNormalizeConfigResolvesPartialRetiredDefaultEntry`, `TestRegisterToolsFlagsUnconfiguredDefaultOnSkip`.
   - `internal/cli`: `TestRunNoArgsPaintsBeforeOptionalDefaultMCPIsReady`, `TestRunMCPDisableSeededExaDefault`, `TestSplitMCPStartupConfigDefersOnlyUnconfiguredDefaults`.
   - `internal/zerocommands`: `TestNewBackendDoctorReportPassesShippedDefaults`.

   Varias solo necesitan invertir la expectativa; las que prueban el arranque diferido necesitan un servidor de fábrica activado de prueba. Hay que decidir además qué pasa con quien ya tenía Exa en uso sin haberlo configurado.
2. **Textos de la interfaz en inglés.** La barra y `/tokens` usan palabras sencillas (*context*, *session*), pero la interfaz no tiene traducción; para usuarios no expertos de habla hispana convendría una. También queda la opción "no volver a preguntar" por archivo, que obliga a aprobar cada archivo nuevo; y compactar los esquemas de `request_permissions` y `ask_user`, que suman unos 1 000 tokens.
3. **Windows.** Consulta las limitaciones de la prueba de escritorio de lean.9.
4. **Sandbox activo sin medir.** En un Ubuntu de GitHub Actions el sandbox de fábrica (`bwrap`) sí deja correr la shell (sección 5.1), así que funciona donde el sistema lo permite; lo que falta es medir tiempos con él. Las mediciones se hicieron con el sandbox desactivado porque en la máquina de pruebas `bwrap` no puede crear espacios de nombres (restricción de AppArmor en Ubuntu). Falta medir lean con el sandbox funcionando.
5. **Por qué Zero necesita más turnos que PI.** 8,1 contra 6,8 por tarea. Candidatos sin confirmar: el formato de salida de `exec_command`, el texto de las herramientas de archivos, y que el modelo reescribe scripts que ya funcionaban (una tarea agotó así los 25 turnos con el entregable ya correcto).
6. **Esfuerzo de razonamiento y tope de turnos.** No se exploraron; se dejaron fijos para comparar en igualdad.
7. **Ponerse al día con el original.** La rama parte de `v0.14.0`; la rama `main` del original ya tiene commits posteriores.
8. **Publicar releases a mano.** Los paquetes del release se compilan y suben a mano (sección 3.1). El flujo `release-artifacts` del original no se usa: se dispara con etiquetas `v*` y por eso las etiquetas de este fork no llevan `v`.
9. **Las tres pruebas que ya fallaban** en `v0.14.0` (sección 5) siguen sin arreglar.

### 0.14.0-lean.10 en pruebas

ACP emite github.com/Twigpine/zero/execution en tool_call_update cuando se confirma el arranque. Una llamada anunciada o autorizada por sí sola no basta. El valor es outside, files o files-network según el envoltorio y su política. El cliente debe contrastarlo con su prueba de red. Windows usa un evento privado que el auxiliar señala tras CreateProcessAsUser. En sistemas sin señal del auxiliar se omite el dato cuando hay envoltorio. El fin de la llamada puede preceder al fin de un proceso largo.

### Extensión de actividad para lean.11

En ACP, el registro de herramientas señala las invocaciones de habilidades y conexiones después de la barrera de permisos. La notificación _zero/toolSizes da el tamaño en bytes del esquema registrado, sin argumentos ni resultados. En Linux con Bubblewrap, --info-fd permite recibir el identificador del proceso hijo por una tubería privada. Si no hay señal no se infiere que la llamada haya arrancado.

### Escritorio privado de lean.12

El auxiliar crea un escritorio aleatorio por comando con permisos de lectura de objetos, creación de ventanas y escritura de objetos para el usuario y la capacidad. No cambia los permisos del escritorio interactivo. Si falla, no lanza el comando. TestPortableCommands en Windows de escritorio con dos copias portables confirmó que R devuelve 42 y cmd, Go y GCC arrancan. Python sigue devolviendo 0xc0000142 y Git falla al abrir /dev/null. No se confirmó la causa de BCrypt.

### Temporales de lean.13

Con ZERO_PROJECT_TEMP=1 y una raíz de proyecto escribible, el auxiliar crea una carpeta temporal aleatoria por comando. Una capacidad nueva permite borrar únicamente sus descendientes. Al salir se intenta quitar la carpeta vacía por su identificador abierto. No se recorre ni borra lo que deje un comando. Una raíz redirigida produce un error. Sin raíz escribible no se añade ningún permiso. TestWindowsPythonExcel requiere ZERO_EXCEL_RUNTIME con el intérprete adaptado y sus bibliotecas.
