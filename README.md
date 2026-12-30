# Campo 2.5.0 para Windows x64
Fuentes completas y reproducibles de la aplicación Campo y del cliente Iceman integrado. La interfaz se ha recuperado del proyecto Campo Android 2.0 y ampliado para escritorio. El código de Campo se ofrece bajo GPL-3.0-or-later; Iceman y las dependencias mantienen sus licencias originales (véanse los ficheros LICENSE). Recursos y cliente de RfidResearchGroup/proxmark3, revisión 029c9b02d, protocolo de capacidades 14. No es una aplicación oficial de RRG.
 
Requisitos de compilación: Linux x64, LLVM-MinGW UCRT (probado release 20250613), Go 1.24.4, CMake 3.22+, Ninja, zip, unzip, patch. Define LLVM_MINGW y ejecuta bash build.sh desde una copia nueva. Los archivos de vendor contienen las fuentes completas originales de Iceman, bzip2 1.0.8, LZ4 1.10.0 y zlib 1.3.1.
 
El ejecutable contiene la interfaz, el cliente Iceman Windows x64 y los recursos. Se usa una ventana de Microsoft Edge/Chrome en modo aplicación con un servidor local autenticado mediante token, en 127.0.0.1. No necesita instalar Python, Termux, TCPUART, Node ni Go. Lee el puerto COM mediante el cliente nativo de Windows. Sin firmware ni flasheo automático.
 
Limitaciones: no se incluye Qt, GD ni Python embebido; los scripts Lua y los diccionarios sí están incluidos. No se ha ejecutado físicamente en Windows con un PM3. Compilación cruzada PE x64 verificada; pruebas del backend compilado Linux y de la interfaz Chromium a 1366x850, importación de datos, edición offline y exportación. La elección del puerto y la comunicación real deben probarse en el equipo de destino.

## 2.0.1
Se independiza la vida del servidor local de la del proceso inicial de Edge/Chrome. El navegador puede delegar la ventana a otro proceso y terminar sin cerrar Campo. Se usa un perfil dedicado, una conexión directa a loopback y un cierre de seguridad por inactividad de cinco minutos cuando no hay un comando en ejecución. Se registra el arranque en CampoData/campo-arranque.log (sin el token de sesión).

## 2.1.0
Consultas de estado asíncronas y condicionales; renderizado de consola limitado y mapa de sectores actualizado únicamente cuando cambia. Detección de UID/SAK cada tres segundos en la pestaña Sectores, cuando el cliente está libre, y verificación previa a operaciones desde esta pestaña. UID distinto o ausencia de tarjeta limpia el estado; no se pueden distinguir dos tarjetas con UID/SAK idénticos sin retirar ambas y dejar que se detecte la ausencia, o pulsar Nueva tarjeta. No retirar la tarjeta durante operaciones. Tamaño 1K/4K manual, con sugerencia automática por SAK. Pruebas Go de transición UID y de resultados dirigidos simulados (go test; antes de ejecutarlo, generar el payload de acuerdo con build.sh). No se ha medido el rendimiento en el PC del usuario ni probado físicamente con el hardware.

## 2.2.0 · T55xx
Pestaña de diagnóstico LF para T55x7 y Q5/T5555. Detecta la configuración actual del chip con Iceman, interpreta el bloque 0 e indica modulación, velocidad, modo de contraseña y máximo bloque. Una lectura puntual de un bloque de laboratorio del 0 al 6 vuelve a detectar primero y se detiene si la protección está activa o la configuración no se confirma. No lee el posible bloque de contraseña 7 desde esta pestaña. Los resultados son instantáneas de la última operación; no se acumulan ni se supone que dos etiquetas con la misma configuración sean la misma. Hay que mantener la etiqueta durante el diagnóstico y usar Nueva etiqueta al cambiarla. El banco offline trabaja con ocho palabras de 32 bits separadas del equipo, editables en hexadecimal o bit a bit; importa y guarda JSON propio de Campo, no volcados de restauración. No hay escritura RF ni clonación de credenciales en esta pestaña. El cliente Iceman integrado es el mismo que en 2.1.0; no se toca el firmware.

Pruebas de esta revisión: compilación PE32+ x86-64; pruebas Go simuladas (detección T55x7 y Q5, lectura dirigida de un bloque, protección, ambigüedad, limpieza y regresión de MIFARE); tests del DOM simulado con Node mediante `node tests/test-t55xx.cjs`; servidor Linux local real con recursos incrustados y control sin dispositivo. No se ha podido ejecutar un navegador completo ni Windows con un Proxmark3 físico en este entorno. La lectura real y el aspecto final requieren comprobación en el equipo de destino.

## 2.3.0 · Clonador NDEF
Copia semántica y verificada de un único registro NFC Forum Text UTF-8 o URI HTTP(S) sencillo (hasta 96 bytes, sin credenciales de URL, consulta ni fragmento) entre dos etiquetas Type 2 NDEF. El lector identifica el origen, lee el registro, comprueba de nuevo que no haya cambiado la etiqueta, y conserva solo el contenido validado. El destino debe ser otro chip con una zona NDEF vacía y anunciada como escribible, capacidad suficiente y formato Type 2 convencional. Se rechazan registros propietarios, múltiples registros, TLV adicionales, tarjetas ocupadas o no compatibles. Los bytes se regeneran desde el registro semántico, no se restaura un volcado; no se copia UID, contraseña, contenido de autenticación ni configuración, ni se cambian bits de bloqueo o formato. Verificación posterior leyendo el mismo destino. Mantener una sola etiqueta sobre la antena durante cada operación; la comprobación de UID no puede detectar dos chips físicos con idéntico UID. Una escritura interrumpida puede dejar el registro incompleto. El UID se usa internamente exclusivamente para comparación. Los archivos temporales de lectura se eliminan al terminar, restablecer o desconectar. El registro del propio cliente Iceman puede conservar salida de la sesión. No es un clonador de credenciales de acceso, transporte ni T55xx.

Pruebas: PE32+ Windows x64, tests Go de parseo de registros, rechazo de etiquetas protegidas/ocupadas/idénticas, cambio de UID y verificación simulada, regresión MIFARE y T55xx. Node: `node tests/test-ndefcopy.cjs` y `node tests/test-t55xx.cjs` (DOM simulado); servidor local Linux real y rutas verificadas sin dispositivo. No se ha ejecutado físicamente en Windows con el Proxmark3 ni comprobado la escritura real. Sin actualización de firmware.

## 2.4.0 · Laboratorio
Identificación gráfica de ISO14443-A MIFARE Classic 1K probable, con Gen1a, Gen2/CUID, Gen1b u otras capacidades a partir de la indicación de Iceman. No se afirma autenticidad ni generación cuando no se confirma. Operaciones RF de laboratorio con una clave A/B aportada por el usuario: crear, leer y copiar una nota Campo estructurada de hasta 9 bytes UTF-8. Solo se permiten los 47 bloques de datos de una Classic 1K, no el fabricante, ni los trailers. El origen debe contener una nota Campo válida y el destino debe ser otro chip con un bloque vacío o con una nota Campo válida. Se comprueba la identidad lógica y el contenido antes de escribir y se verifica leyendo después. La comparación de UID no distingue dos chips físicos con el mismo UID. No se recuperan claves en este flujo, ni se restaura un volcado, modifica el UID o las condiciones de seguridad, ni se copian credenciales de acceso/transporte. Mantener una sola tarjeta en la antena durante el comando. Al interrumpir una operación, comprobar el bloque. Las claves de esta pestaña no se guardan en la interfaz ni en el inventario; el cliente Iceman puede conservar comandos en su propio registro.

Editor offline MIFARE Classic 1K con 64 bloques y 16 sectores, etiquetado de fabricante y trailers, representación hexadecimal/ASCII, lectura local de .bin/.mfd de exactamente 1024 bytes o JSON propio de Campo y guardado de proyecto JSON. No se envían los volcados a la radio desde este editor. Comparador offline de dos archivos 1K, número de bytes/bloques diferentes, porcentaje de coincidencia y diferencias resaltadas por byte. Inventario local en el perfil del navegador, exportable como JSON, con tipo/variante/notas y fichas sugeridas a partir del diagnóstico HF y T55xx; no guarda UID completos ni claves. T55xx añade downlink, AOR, inversión, secuencia y modo extendido si Iceman los informa, sin incorporar escritura RF o clonador LF. Se conservan las pestañas NDEF, T55xx, sectores, consola y archivos de la versión anterior.

Pruebas: PE32+ Windows x64; tests Go simulados del flujo de notas (lectura, rechazo de UID idéntico y de datos ajenos al laboratorio, bloques restringidos, verificación), detección Gen2 y regresión MIFARE/T55xx/NDEF; tests DOM simulado con Node (`node tests/test-mflab.cjs`, `node tests/test-t55xx.cjs`, `node tests/test-ndefcopy.cjs`); servidor local Linux real con recursos incrustados y comprobación de la API sin lector. No se ha ejecutado físicamente en Windows con Proxmark3 ni en un navegador completo. No hay cambios en firmware.

## 2.5.0 · Inspector visual y copia de conjuntos

---------
El mapa incluye indicadores A/B por sector, un inspector de sus bloques,
diferenciación de fabricante/datos/trailer y el rango numérico correcto en
Classic 1K y 4K. Los colores muestran resultados registrados, no permisos.
Las herramientas de auditoría existentes no han cambiado: AutoPwn,
comprobación y Recuperación dirigida (Hardnested de una clave). No se
incluye un nuevo selector de Nested ni recuperación simultánea de claves.
El botón Seleccionar sus bloques de datos en Laboratorio permite añadir
los bloques de datos de un sector 1K al conjunto de prueba.

LABORATORIO > COPIA DE CONJUNTOS
-------------------------------
- Selecciona de 1 a 47 bloques de datos, o usa Todos los datos. Pulsa
  S 00 a S 15 para añadir/quitar un sector. Los 17 bloques reservados
  (fabricante y trailers) no pueden seleccionarse.
- Escribe notas Campo de hasta 9 bytes UTF-8 por bloque o usa Rellenar
  ejemplo para generar notas LAB-xx. Máximo teórico: 423 bytes de texto.
- Con una tarjeta de laboratorio y la misma clave A/B conocida en todos
  los bloques seleccionados, escribe el conjunto. Espera la verificación.
- Sin cambiar la selección, lee el conjunto de origen. Deben ser notas
  Campo válidas. Las notas y posiciones se muestran en el origen guardado.
- Coloca otra tarjeta de laboratorio (UID distinto); introduce su clave
  conocida de los bloques y pulsa Copiar conjunto y verificar.
- El destino se inspecciona entero primero y deben ser bloques vacíos o
  notas Campo válidas. Cada escritura se relee y verifica por separado.
- La copia conserva las posiciones del origen guardado. No copia los UID,
  claves A/B, configuración de seguridad, bloques de fabricante ni trailers.
  No restaura volcados arbitrarios ni credenciales de acceso/transporte.
- Mantén una única tarjeta en la antena durante cada operación. La
  identificación por UID no distingue dos chips con UID idéntico. Una
  interrupción puede dejar una copia parcial; lee el destino para comprobarlo.
  El cliente Iceman puede conservar comandos en su registro local.
- Las otras pestañas (T55xx, NDEF, notas individuales, editor/comparador
  offline, inventario, consola y archivos) permanecen disponibles. No hay
  clonación RF de T55xx.

PRUEBAS REALIZADAS
------------------
Compilación Go de Windows PE32+ x64 y Linux. Pruebas Go de todas las
operaciones de laboratorio, incluidos lotes, selección, rechazo de
bloques reservados y datos ajenos a Campo, preflight, UID distinto,
verificación, fallo parcial y regresiones. Tests JavaScript de DOM
simulado de interfaz y nuevo mapa. Servidor local Linux real: recursos
y API sin dispositivo. No se pudo lanzar Chromium completo en el entorno
de compilación (falta su binario) y no se probó físicamente Windows
ni escritura/lectura RF con un Proxmark3. Comprueba primero con unos
pocos bloques de dos tarjetas de prueba; no utilices tarjetas operativas.

La edición se distribuye con fuentes y licencias en un ZIP separado.
