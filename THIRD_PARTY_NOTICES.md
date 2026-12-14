# 第三方文件声明

本仓库的代码按 `LICENSE.md`（PolyForm Strict License 1.0.0）授权，**但下面这些第三方文件除外**：它们原样收录在仓库里，仍然按各自的许可证授权。

| 文件 | 项目 | 版本 | 许可证 |
|---|---|---|---|
| `static/vendor/alpine.csp.min.js` | [Alpine.js](https://github.com/alpinejs/alpine)（`@alpinejs/csp`） | 3.17.1 | MIT |
| `static/vendor/Sortable.min.js` | [SortableJS](https://github.com/SortableJS/Sortable) | 1.15.6 | MIT |
| `static/vendor/htmx.min.js` | [htmx](https://github.com/bigskysoftware/htmx) | 2.0.10 | 0BSD |
| `static/vendor/easymde/easymde.min.js`、`easymde.min.css` | [EasyMDE](https://github.com/Ionaru/easy-markdown-editor)（后台的 Markdown 编辑器，192 轮） | 2.21.0 | MIT |
| 同上，打包在 `easymde.min.js` 里 | [CodeMirror 5](https://github.com/codemirror/codemirror5) | 5.65.15 | MIT |
| 同上 | [marked](https://github.com/markedjs/marked) | 4.x（EasyMDE 声明 `^4.1.0`） | MIT |
| 同上 | [codemirror-spell-checker](https://github.com/sparksuite/codemirror-spell-checker) | 1.1.2 | MIT |
| 同上 | [Typo.js](https://github.com/cfinke/Typo.js)（拼写检查用，本站关掉了拼写检查） | 1.x | BSD-3-Clause（发行包的 README 写明「Modified BSD License」，包里没有单独的许可证文本） |
| `server/internal/platform/auth/common-passwords.txt.gz` | [Django](https://github.com/django/django) 自带的常见密码表（`django/contrib/auth/common-passwords.txt.gz`，225 轮嵌进新栈的密码校验） | 6.0 | BSD-3-Clause |
| `web/apps/site/public/assets/fonts/harmonyos/HarmonyOS_Sans_{Thin,Light,Regular,Medium,Semibold,Bold,Black}.ttf`、`HarmonyOS_SansSC_{Thin,Light,Regular,Medium,Semibold,Bold,Black}.ttf` | [HarmonyOS Sans](https://developer.huawei.com/consumer/cn/design/resource/)（华为终端有限公司；330 轮按用户要求全站中英文字体，331 轮按用户「全量」收录全部 7 档字重；取自官方字体包 `https://developer.huawei.com/images/download/next/HarmonyOS-Sans-v3.zip`，逐字节未修改、未子集化、未转格式；许可证全文 `harmonyos/LICENSE.txt` 取自 OpenHarmony 官方仓库 `global_system_resources/LICENSE_Fonts`，与字体包内 `LICENSE.txt` 仅行尾空格不同；按许可证第 2 条在网站页脚注明「字体使用 HarmonyOS Sans」。316 轮的 Chakra Petch 子集已删除） | 字体包 2025-03 版（字体内部版本 2.400） | HarmonyOS Sans Fonts License Agreement（免版税，可嵌入未修改副本，不得修改、不得单独分发字体） |

通过 `uv` 安装的 Python 依赖不在仓库里，许可证见各自的发行包。

通过 `pnpm` 安装的 Web 类型检查开发依赖也不原样收录：`vue-tsc 3.3.12`（MIT，Vue language-tools）、`typescript 6.0.3`（Apache-2.0，Microsoft TypeScript）、`@types/node 24.19.2`（MIT，DefinitelyTyped）。版本由 `web/pnpm-lock.yaml` 固定，许可证核对 npm 发行包元数据；类型工具不进入浏览器生产包。

**上海交通大学校徽**（`static/img/sjtu-emblem.svg`）不是开源文件，也不按本仓库的许可证授权：校徽的一切权利属于上海交通大学。文件取自 [weijianwen/SJTU-logo-banner](https://github.com/weijianwen/SJTU-logo-banner) 的 `SJTU_LOGO/SVG/sjtulogored.svg`（该仓库没有许可证文件），本站只把画布从整页 A4 裁到校徽本身（`viewBox`），图形没有改动。`static/img/sjtu-emblem-body.svg` 和 `static/img/sjtu-emblem-gear.svg` 是从它拆出来的两层（齿轮那一圈和其余部分，`manage.py render_emblem_layers` 生成，图形同样没有改动），权利状况和原文件一样。只用在首页首屏：半透明地印在首屏图上，齿轮那一圈慢慢转（设计 13.2.5）。用户 2026-09-26 决定使用。复制本仓库时不要连同这三个文件一起使用。

**《守望先锋》英雄头像、官方海报原画、首页主视觉、英雄横幅、段位徽章与位置图标**（`web/apps/site/public/assets/ow/avatars/*.webp`、`posters/*.webp`、`key-art/*.webp`、`banners/*.webp`、`ranks/*.webp`、`roles/*.svg`）不是开源文件，也不按本仓库的许可证授权：《守望先锋》（Overwatch®）名称、英雄角色形象及相关美术素材的一切著作权与商标权均归暴雪娱乐（Blizzard Entertainment, Inc.）所有。文件取自《守望先锋》国服官方网站公开英雄与媒体页（`https://ow.blizzard.cn/heroes/`、`https://ow.blizzard.cn/media/`），仅按同源 `img-src 'self'` 安全策略转码为本地 WebP 静态尺寸，用作非商业学生玩家社区成员未上传头像及文章未上传封面时的默认回退展示（313 轮用户决定收录；页脚同步标注暴雪娱乐版权归属）。`key-art/heroes-lineup-*.webp` 取自《守望先锋》官方网站首页首屏静态图（`https://overwatch.blizzard.com/` 的 `2600_F2P_Masthead_Fallback.jpg`），转码为 2400 与 1280 宽两档 WebP，用作后台未上传首页大图时的首页首屏默认主视觉（325 轮用户决定「英雄群像主视觉」）。`banners/*.webp` 取自官方网站英雄页的 2600 宽英雄横幅（`https://overwatch.blizzard.com/zh-tw/heroes/<英雄>/` 的 `2600_<英雄>.jpg`），转码为 1200 宽（成员名片底图）、400 宽（个人资料页名片背景选择器缩略图）与 2400 宽（栏目页头）WebP，328 轮扩充为官网 41 位英雄页的全部标准横幅，供成员自选名片背景；`ranks/*.webp`（段位徽章 9 档与段数翼章 1–5）与 `roles/*.svg`（坦克、输出、支援、开放位置图标）取自官方网站生涯页使用的 `https://static.playoverwatch.com/images/pages/career/icons/` 资源，徽章按原尺寸无损转码、图标原样收录（326 轮用户决定「游戏名片式」用户名片与「收录官方徽章」）。313 轮自绘的 `tactical/*.svg` 活动封面已在 326 轮删除，活动默认封面改用 `posters/`。复制本仓库用于其他用途时请自行移除 `avatars/`、`posters/`、`key-art/`、`banners/`、`ranks/` 与 `roles/` 目录下的暴雪娱乐美术素材。

---

## Alpine.js

```
MIT License

Copyright © 2019-2025 Caleb Porzio and contributors

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

## SortableJS

```
MIT License

Copyright (c) 2019 All contributors to Sortable

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

## htmx

```
Zero-Clause BSD
=============

Permission to use, copy, modify, and/or distribute this software for
any purpose with or without fee is hereby granted.

THE SOFTWARE IS PROVIDED “AS IS” AND THE AUTHOR DISCLAIMS ALL
WARRANTIES WITH REGARD TO THIS SOFTWARE INCLUDING ALL IMPLIED WARRANTIES
OF MERCHANTABILITY AND FITNESS. IN NO EVENT SHALL THE AUTHOR BE LIABLE
FOR ANY SPECIAL, DIRECT, INDIRECT, OR CONSEQUENTIAL DAMAGES OR ANY
DAMAGES WHATSOEVER RESULTING FROM LOSS OF USE, DATA OR PROFITS, WHETHER IN
AN ACTION OF CONTRACT, NEGLIGENCE OR OTHER TORTIOUS ACTION, ARISING OUT
OF OR IN CONNECTION WITH THE USE OR PERFORMANCE OF THIS SOFTWARE.
```

---

## EasyMDE

```
The MIT License (MIT)

Copyright (c) 2015 Sparksuite, Inc.
Copyright (c) 2017 Jeroen Akkerman.

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

---

## CodeMirror 5（打包在 EasyMDE 里）

```
MIT License

Copyright (C) 2017 by Marijn Haverbeke <marijn@haverbeke.berlin> and others

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in
all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN
THE SOFTWARE.
```

---

## marked（打包在 EasyMDE 里）

```
# License information

## Contribution License Agreement

If you contribute code to this project, you are implicitly allowing your code
to be distributed under the MIT license. You are also implicitly verifying that
all code is your original work. `</legalese>`

## Marked

Copyright (c) 2018+, MarkedJS (https://github.com/markedjs/)
Copyright (c) 2011-2018, Christopher Jeffrey (https://github.com/chjj/)

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in
all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN
THE SOFTWARE.

## Markdown

Copyright © 2004, John Gruber
http://daringfireball.net/
All rights reserved.

Redistribution and use in source and binary forms, with or without modification, are permitted provided that the following conditions are met:

* Redistributions of source code must retain the above copyright notice, this list of conditions and the following disclaimer.
* Redistributions in binary form must reproduce the above copyright notice, this list of conditions and the following disclaimer in the documentation and/or other materials provided with the distribution.
* Neither the name “Markdown” nor the names of its contributors may be used to endorse or promote products derived from this software without specific prior written permission.

This software is provided by the copyright holders and contributors “as is” and any express or implied warranties, including, but not limited to, the implied warranties of merchantability and fitness for a particular purpose are disclaimed. In no event shall the copyright owner or contributors be liable for any direct, indirect, incidental, special, exemplary, or consequential damages (including, but not limited to, procurement of substitute goods or services; loss of use, data, or profits; or business interruption) however caused and on any theory of liability, whether in contract, strict liability, or tort (including negligence or otherwise) arising in any way out of the use of this software, even if advised of the possibility of such damage.
```

---

## codemirror-spell-checker（打包在 EasyMDE 里）

```
The MIT License (MIT)

Copyright (c) 2015 Wes Cossick

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

---

## Django 常见密码表

`server/internal/platform/auth/common-passwords.txt.gz` 原样来自 Django 6.0 的 `django/contrib/auth/common-passwords.txt.gz`，按 BSD-3-Clause 授权：

```
Copyright (c) Django Software Foundation and individual contributors.
All rights reserved.

Redistribution and use in source and binary forms, with or without modification,
are permitted provided that the following conditions are met:

    1. Redistributions of source code must retain the above copyright notice,
       this list of conditions and the following disclaimer.

    2. Redistributions in binary form must reproduce the above copyright
       notice, this list of conditions and the following disclaimer in the
       documentation and/or other materials provided with the distribution.

    3. Neither the name of Django nor the names of its contributors may be
       used to endorse or promote products derived from this software without
       specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS" AND
ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE IMPLIED
WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE
DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT OWNER OR CONTRIBUTORS BE LIABLE FOR
ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES
(INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES;
LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON
ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE OF THIS
SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
```

## 290：独立后台交互依赖

CodeMirror 6（`@codemirror/state`、`view`、`commands`、`lang-markdown`、`language`）与 SortableJS 用于本轮已批准的编辑器和编排交互；官方 npm 元数据逐包核对为 MIT。实际版本以 `web/pnpm-lock.yaml` 为准。官方许可入口：

- https://github.com/codemirror/view/blob/main/LICENSE
- https://github.com/codemirror/lang-markdown/blob/main/LICENSE
- https://github.com/SortableJS/Sortable/blob/master/LICENSE

Markdown 使用现代 `@codemirror/lang-markdown` 与 `@codemirror/language` 接口，不依赖早期文档所写的独立 `@codemirror/streamparser` 包。

## Playwright（293 收尾浏览器验收）

Playwright 1.64.0 / playwright-core（Microsoft），Apache-2.0。仅验收脚本使用，不打进站点。用户在 frontend-migration 第10节第3项及291批次批准；编码前从官方 npm registry核对版本、许可证及Node>=20。源码与许可证：https://github.com/microsoft/playwright/blob/main/LICENSE 。锁文件由测试机生成。
