# The Wayfarer's Vantage Russian translation wrapper

Source for snegear's [Russian translation, version 1](https://www.nexusmods.com/skyrimspecialedition/mods/201294). It corresponds to `SKSE/Plugins/KnowYourRoads/KnowYourRoadsGen.exe` in `The Wayfarer'S Vantage - Russian.zip`.

The wrapper runs the upstream generator with Russian string tables by default and localizes the generated map and minimap placement SWFs. The archive's second executable, `KnowYourRoadsGen.original.exe`, is the unmodified generator from the [original mod](https://www.nexusmods.com/skyrimspecialedition/mods/200047), renamed so the wrapper can launch it.

## Build the wrapper

Use Windows x64, Python 3 (verified with 3.13), and Go 1.26.1. Download the [upstream source and modder's guide](https://www.nexusmods.com/skyrimspecialedition/mods/200047?tab=files&file_id=842824). Place its `flash/avm.py` and `flash/mapov.py` under `Source And Modders Guide/flash/` in this repository. The upstream files are supplied by the original author through that download.

Run from this repository's root in PowerShell:

```powershell
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
$env:GOAMD64 = 'v1'
$env:CGO_ENABLED = '0'
python -B ./cards.py
go build -trimpath -ldflags '-s -w' -o KnowYourRoadsGen.exe ./main.go
Get-FileHash ./KnowYourRoadsGen.exe -Algorithm SHA256
```

`cards.py` generates `card-stock.bin` and `card-ru.bin` beside `main.go`. Go embeds them in the executable. The rebuilt executable was verified byte for byte against the copy in the translation archive.

Expected SHA-256:

`319858d30062eada9c8dc8444556a264137347177a46053db812c224c4872bfd`
