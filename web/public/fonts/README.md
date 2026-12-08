# 页面标题字体

主标题使用 Adobe [思源宋体 SC 2.003R](https://github.com/adobe-fonts/source-han-serif) SemiBold（600）。正文使用设计系统的系统字体，不加载其他中文网络字体。

`web/src/assets/fonts/mingde-title-serif.woff2` 按《通用规范汉字表》（2013 年，8105 字）生成，另加 ASCII 与常用中文标点，共 8224 个字符、约 2.2 MB。字表存放在 `scripts/general-standard-chinese.txt`，不扫描页面文字，因此校务界面新增汉字时无需重新生成字体；表外的生僻字由系统宋体回退显示。

字体内部名称为 Mingde Serif Title，保留同目录的 `OFL.txt` 许可。字体由 Vite 生成带内容哈希的资源地址，更新后不会复用旧字体缓存。

需要换成其他字重或上游新版本时，安装 FontTools 与 Brotli，然后重新生成：

```sh
python -m pip install fonttools brotli
python scripts/build-volunteer-font.py /path/to/SourceHanSerifCN-SemiBold.otf
```
