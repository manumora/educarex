# Wifi educarex para Windows

Un único programa, `educarex-wifi.exe`, que configura y conecta la wifi `educarex` en portátiles personales con Windows 10 u 11 (64 bits).

> **Estado: compilado, pero sin validar en Windows real.** No lo repartas hasta completar la [lista de pruebas](#lista-de-pruebas).

## Uso

1. En el centro, haz doble clic en `educarex-wifi.exe`.
2. Escribe tu usuario y tu contraseña de Rayuela y pulsa **Conectar**.
3. Si Windows pide permiso para instalar un componente, pulsa **Sí**.

El equipo se conectará solo a partir de entonces. No hace falta Internet para usarlo.

El programa no está firmado, así que Windows puede mostrar «Windows protegió su PC». En ese caso: **Más información > Ejecutar de todas formas**.

## Qué hace

1. Instala el plugin EAP-GTC de Aruba (incluido) si falta. Es el único paso que pide permisos de administrador, salvo que haya que borrar un perfil antiguo.
2. Crea el perfil WPA2-Enterprise, PEAP + EAP-GTC, para el usuario actual.
3. Guarda las credenciales en el perfil. La contraseña se cifra con DPAPI, igual que hace el plugin.
4. Conecta. Si el plugin abre su diálogo en inglés, el programa lo rellena.

Registro: `%LOCALAPPDATA%\educarex-wifi\log.txt` (y `msi.log`). No contiene usuarios de Rayuela ni contraseñas.

## Compilar desde Linux

Solo hacen falta Docker y make:

```sh
make build   # pruebas y dist/educarex-wifi.exe
make test
```

## Lista de pruebas

Repetir en Windows 10 y en Windows 11 24H2 o posterior:

- [ ] Equipo limpio: conecta sin mostrar más ventanas que la del permiso.
- [ ] El registro dice «credenciales guardadas en el perfil». Si dice «no guardadas de antemano», anotar el motivo.
- [ ] Tras reiniciar, se conecta solo y no vuelve a pedir la contraseña.
- [ ] Contraseña errónea: lo indica y permite reintentar.
- [ ] Perfil `educarex` ya creado con el script antiguo o a mano.
- [ ] Plugin ya instalado: no pide permisos.
- [ ] Permiso de administrador rechazado, wifi apagada y equipo fuera del centro.
- [ ] Contraseña con tildes, eñes o símbolos.

Se puede ensayar sin ir al centro con un Windows y un punto de acceso `hostapd` propio (SSID `educarex`, PEAP/GTC y un usuario ficticio).

## Limitaciones conocidas

- **Seguridad:** el perfil no comprueba el certificado del servidor, igual que el manual oficial. Un punto de acceso falso llamado `educarex` podría capturar contraseñas de Rayuela. Para evitarlo hay que pedir a la Consejería la CA y el nombre del servidor, y añadirlos a `assets/educarex.xml`.
- **Windows 11 24H2:** hay un informe sin solución confirmada de un módulo EAP-GTC de terceros que no funciona. No identifica cuál.
- **ARM:** no es compatible, porque el plugin es x64.
- **Licencia:** antes de publicar el programa, confirmar que se puede redistribuir el MSI de Aruba.
- No usar en equipos compartidos: las credenciales quedan guardadas en la cuenta de Windows.
