# Only statement bytes arrive on stdin. No paths or bill data in arguments.
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Runtime.WindowsRuntime
$null = [Windows.Storage.Streams.InMemoryRandomAccessStream,Windows.Storage.Streams,ContentType=WindowsRuntime]
$null = [Windows.Storage.Streams.DataWriter,Windows.Storage.Streams,ContentType=WindowsRuntime]
$null = [Windows.Graphics.Imaging.BitmapDecoder,Windows.Graphics.Imaging,ContentType=WindowsRuntime]
$null = [Windows.Graphics.Imaging.SoftwareBitmap,Windows.Graphics.Imaging,ContentType=WindowsRuntime]
$null = [Windows.Media.Ocr.OcrEngine,Windows.Foundation,ContentType=WindowsRuntime]
$null = [Windows.Media.Ocr.OcrResult,Windows.Foundation,ContentType=WindowsRuntime]
$null = [Windows.Globalization.Language,Windows.Globalization,ContentType=WindowsRuntime]
$asTask = [System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object {
    $_.Name -eq 'AsTask' -and $_.IsGenericMethod -and $_.GetParameters().Count -eq 1 -and
    $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation' + [char]96 + '1'
} | Select-Object -First 1
function Wait-WindowsOperation($operation, [Type]$type) {
    $task = $asTask.MakeGenericMethod($type).Invoke($null, @($operation))
    return $task.GetAwaiter().GetResult()
}
$bytes = [IO.MemoryStream]::new()
[Console]::OpenStandardInput().CopyTo($bytes)
$stream = [Windows.Storage.Streams.InMemoryRandomAccessStream]::new()
$writer = [Windows.Storage.Streams.DataWriter]::new($stream)
$writer.WriteBytes($bytes.ToArray())
$null = Wait-WindowsOperation $writer.StoreAsync() ([uint32])
$writer.DetachStream() | Out-Null
$stream.Seek(0)
$pages = 1
if ($desktopScan -and $bytes.Length -ge 5 -and [Text.Encoding]::ASCII.GetString($bytes.GetBuffer(),0,5) -eq '%PDF-') {
    $null = [Windows.Data.Pdf.PdfDocument,Windows.Data.Pdf,ContentType=WindowsRuntime]
    $null = [Windows.Data.Pdf.PdfPageRenderOptions,Windows.Data.Pdf,ContentType=WindowsRuntime]
    $pdf = Wait-WindowsOperation ([Windows.Data.Pdf.PdfDocument]::LoadFromStreamAsync($stream)) ([Windows.Data.Pdf.PdfDocument])
    $pages = $pdf.PageCount
    $page = $pdf.GetPage($pageNumber)
    $stream = [Windows.Storage.Streams.InMemoryRandomAccessStream]::new()
    $options = [Windows.Data.Pdf.PdfPageRenderOptions]::new()
    $scale = [Math]::Min(3.0, 2800.0 / [Math]::Max($page.Size.Width,$page.Size.Height))
    $options.DestinationWidth = [uint32]($page.Size.Width * $scale)
    $options.DestinationHeight = [uint32]($page.Size.Height * $scale)
    $actionTask = [System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object {
        $_.Name -eq 'AsTask' -and !$_.IsGenericMethod -and $_.GetParameters().Count -eq 1 -and
        $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncAction'
    } | Select-Object -First 1
    $render = $actionTask.Invoke($null, @($page.RenderToStreamAsync($stream,$options)))
    $render.GetAwaiter().GetResult() | Out-Null
    $page.Dispose()
    $stream.Seek(0)
}
$decoder = Wait-WindowsOperation ([Windows.Graphics.Imaging.BitmapDecoder]::CreateAsync($stream)) ([Windows.Graphics.Imaging.BitmapDecoder])
if ($decoder.PixelWidth -gt 6000 -or $decoder.PixelHeight -gt 6000 -or $decoder.PixelWidth * [long]$decoder.PixelHeight -gt 18000000) { exit 3 }
$bitmap = Wait-WindowsOperation $decoder.GetSoftwareBitmapAsync() ([Windows.Graphics.Imaging.SoftwareBitmap])
$language = [Windows.Globalization.Language]::new("zh-Hans-CN")
$engine = [Windows.Media.Ocr.OcrEngine]::TryCreateFromLanguage($language)
if (!$engine) { $engine = [Windows.Media.Ocr.OcrEngine]::TryCreateFromUserProfileLanguages() }
if (!$engine -and !$desktopScan) { exit 2 }
if ($engine) { $result = Wait-WindowsOperation $engine.RecognizeAsync($bitmap) ([Windows.Media.Ocr.OcrResult]) }
$words = @(foreach ($line in $result.Lines) {
    foreach ($word in $line.Words) {
        $box = $word.BoundingRect
        ,@($word.Text, $box.X, $box.Y, $box.Width, $box.Height)
    }
})
[Console]::OutputEncoding = [Text.UTF8Encoding]::new($false)
if ($desktopScan) {
    $stream.Seek(0)
    $image = [IO.MemoryStream]::new()
    [System.IO.WindowsRuntimeStreamExtensions]::AsStreamForRead($stream).CopyTo($image)
    Add-Type -AssemblyName System.Drawing
    $image.Position = 0
    $source = [Drawing.Image]::FromStream($image)
    $scale = [Math]::Min(1.0, 900.0 / [Math]::Max($source.Width,$source.Height))
    $thumb = [Drawing.Bitmap]::new($source,[int][Math]::Max(1.0,($source.Width*$scale)),[int][Math]::Max(1.0,($source.Height*$scale)))
    $output = [IO.MemoryStream]::new()
    $thumb.Save($output,[Drawing.Imaging.ImageFormat]::Bmp)
    [Console]::Write((ConvertTo-Json -InputObject @{pages=$pages;words=$words;preview=[Convert]::ToBase64String($output.ToArray())} -Compress -Depth 5))
} else {
    [Console]::Write((ConvertTo-Json -InputObject $words -Compress -Depth 4))
}
