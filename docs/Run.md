


## 編譯
go build -ldflags "-H windowsgui -s -w" -o yehnote.exe ./app

## 執行
.\yehnote.exe

## 清除舊資料
Remove-Item -Recurse -Force data\