# UnaxForge

Launcher de juegos para Windows. Detecta juegos instalados y permite mantener una biblioteca personal con temas y paneles de recomendaciones basados en datos.

## Instalar

Descarga `UnaxForge.exe` desde la [última versión publicada](https://github.com/u0091707336-sudo/unaxforge/releases/latest) y ejecútalo. UnaxForge pregunta antes de instalarse y guarda la biblioteca y los mods en el perfil del usuario.

Cuando hay una versión más reciente, la aplicación pregunta si quieres actualizar. Si eliges **Sí, actualizar**, descarga la nueva versión, cierra el launcher anterior y su ventana, reemplaza el ejecutable instalado e inicia la versión nueva. Si eliges **Más tarde**, conserva la versión actual y vuelve a preguntar en el siguiente inicio.

## Compilar

Se necesita Go 1.21 o posterior. Desde la carpeta del proyecto:

```powershell
$env:CGO_ENABLED = '0'
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
go build -trimpath -ldflags "-H windowsgui -X main.version=1.4 -X main.updateRepo=u0091707336-sudo/unaxforge" -o UnaxForge.exe .
```

Al enviar una etiqueta de versión, por ejemplo `v1.4`, a GitHub, una acción compila y publica automáticamente la versión para Windows. El actualizador busca `UnaxForge.exe` en la última publicación del repositorio.

## Desarrollo

```powershell
go test ./...
```

En otros sistemas, la compilación usa juegos de muestra para facilitar el desarrollo. La instalación y la sustitución de versiones solo funcionan en Windows.
