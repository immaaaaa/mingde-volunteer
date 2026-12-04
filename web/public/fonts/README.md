# 页面标题字体

主标题使用 Adobe [思源宋体 SC 2.003](https://github.com/adobe-fonts/source-han-serif) SemiBold（600）。正文使用设计系统的系统字体，不加载其他中文网络字体。

`web/src/assets/fonts/mingde-title-serif.woff2` 是覆盖校务页面静态中文和 ASCII 的子集，修改后的内部名称为 Mingde Serif Title。保留同目录发布的 `OFL.txt` 许可。字体由 Vite 生成带内容哈希的资源地址，更新后不会复用旧字体缓存。

校务界面增加新汉字后，安装 FontTools 与 Brotli，并使用官方源文件重新生成：

```sh
python -m pip install fonttools brotli
python scripts/build-volunteer-font.py /path/to/SourceHanSerifSC-SemiBold.otf
```
