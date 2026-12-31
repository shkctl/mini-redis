## 前言

笔者平时喜欢阅读一些开源中间件的源码，了解其中的设计思路，偶尔也会挑几个感兴趣的项目自己动手复刻一番。

Redis 便是其中之一。

在动手之前，笔者也看过网上一些复刻 Redis 的开源项目。倒也不是说这些项目写得不好，只是读起源码来，总觉得少了那么一点 Redis 的味道。

就拿字典来说，借助 Go 语言内置的 `map`，我们很容易就能实现键值对的存取。可这么一来，Redis 是如何解决哈希冲突的，又是如何通过渐进式再哈希完成扩缩容的，反倒无从了解了。

笔者本身是一名 Java 开发者，对 C 语言并不十分熟悉。在调研了几门编程语言之后，发现 Go 语言颇合笔者的心意。

一方面，Go 语言有着与 Java 类似的自动内存管理机制，另一方面，又保留了 C 语言中结构体、指针等设计。对于一个写惯了 Java，又想复刻 Redis 的开发者来说，倒是一个不错的选择。

2024 年 9 月 1 日，笔者提交了 mini-redis 的[第一版代码](https://github.com/shark-ctrl/mini-redis/commit/bcaf9e237a0051e40aa958e181ea0829f5688453)。当时只支持 `PING` 和 `COMMAND` 两条指令。

那会儿笔者还没用上 AI 编程工具，读一段 Redis 源码，就试着用 Go 写一段。用现在的话说，算是「古法编程」了。

在复刻的过程中，笔者尽可能地沿用了 Redis 原有的设计思路，甚至连数据结构和函数的命名也尽量与原版保持一致，方便读者对照源码阅读。

当然，既然选用了 Go 语言，自然也要发挥它的长处。

以客户端请求的处理为例，mini-redis 为每个客户端连接分配一个 goroutine，负责读取和解析请求，再通过 channel 将解析好的请求交由同一个 goroutine 逐条执行，保留了 Redis 串行执行命令的设计。

在复刻 Redis 的过程中，最让笔者着迷的，还是它在底层数据结构上的一些巧妙设计。

- **[字典](https://mp.weixin.qq.com/s/H0M3ZD6o7bu4yiLiyyd9Kw)**　Redis 如何通过动态扩缩容，在内存利用率与读写性能之间取得平衡？又是如何借助渐进式再哈希，降低数据迁移对请求耗时的影响？
- **[整数集合](https://mp.weixin.qq.com/s/pTbQpu8SKmo08_bkaqnuDg)**　如何根据整数的取值范围，精细控制每个元素占用的内存空间，尽可能避免不必要的内存浪费？
- **[有序集合](https://mp.weixin.qq.com/s/u46O5HNopskSQtml2MHIow)**　字典擅长查找，跳表擅长维护有序性，Redis 又是如何将两者结合起来，兼顾成员分值查询与排名查询的效率？

这几块也是笔者个人最喜欢的部分。如果你有兴趣了解 mini-redis，十分推荐从这几篇文章读起。

## 先把 mini-redis 跑起来

如果你已经安装了 Go 语言开发环境，那么在项目根目录下执行一条命令，就可以启动 mini-redis 了。

```bash
go run .
```

如果你希望将其编译为 Linux AMD64 环境下的可执行文件，笔者也提供了相应的编译脚本。

```bash
./build-linux.sh
```

编译完成后，在 Linux AMD64 环境的项目根目录下执行以下命令。

```bash
./bin/redis-server
```

启动成功后，控制台会输出如下信息。

```text
this redis server address: localhost:6379
event loop is listening and waiting for client connection.
```

此时，另开一个终端，通过 `redis-cli` 连接 mini-redis，试着执行几条我们平时再熟悉不过的指令。

```console
$ redis-cli

127.0.0.1:6379> PING
PONG

127.0.0.1:6379> SET views 1
OK

127.0.0.1:6379> INCR views
(integer) 2

127.0.0.1:6379> GET views
"2"
```

如果想了解当前版本支持哪些指令，直接执行 `COMMAND` 即可。

## mini-redis 目前实现了哪些功能？

截至目前，mini-redis 已经实现了客户端连接管理、RESP 协议解析、命令分发与执行等基础功能，并支持以下指令。

| 功能模块 | 支持的指令 |
| --- | --- |
| 基础指令 | `PING`、`COMMAND` |
| 字符串 | `SET`、`GET`、`INCR`、`DECR` |
| 列表 | `RPUSH`、`LPOP`、`LINDEX`、`LRANGE` |
| 哈希 | `HSET`、`HMSET`、`HSETNX`、`HGET`、`HMGET`、`HGETALL`、`HDEL` |
| 有序集合 | `ZADD`、`ZREM`、`ZCARD`、`ZRANK` |
| 渐进式遍历 | `SCAN` |
| 慢查询日志 | `SLOWLOG GET`、`SLOWLOG LEN`、`SLOWLOG RESET` |

## 值得一读的底层数据结构

相比于指令的复刻，笔者在底层数据结构的实现上花了更多的心思。其中，以下几块尤其值得一读。

| 数据结构 | 核心实现 | 源码入口 |
| --- | --- | --- |
| 字典（Dict） | 哈希冲突处理、动态扩缩容、渐进式再哈希 | [`dict.go`](dict.go) |
| 整数集合（Intset） | 二分查找、有序插入、根据数值范围动态升级编码 | [`intset.go`](intset.go) |
| 有序集合（ZSet） | 字典与跳表的组合设计、跳表层级与跨度维护、排名计算 | [`t_zset.go`](t_zset.go) |
| 双向链表（Adlist） | 节点插入、删除、双向遍历与索引定位 | [`adlist.go`](adlist.go) |

## 接下来还打算复刻什么？

随着 mini-redis 功能的不断完善，一些原本不需要考虑的问题也逐渐浮现了出来。

比如，我们给一个键设置了过期时间，之后却再也没有访问过它，那么这个键占用的内存什么时候才能被回收呢？

又比如，字典正在进行渐进式再哈希，恰好此时客户端不再发起读写请求，剩余的元素又该由谁来完成迁移呢？

带着这些问题，笔者也梳理了一下后续的复刻计划。

- [ ] **集合（Set）**　结合整数集合与字典两种底层数据结构，实现集合的常用指令及底层编码转换。
- [ ] **周期性任务（`serverCron`）**　复刻 Redis 的周期性任务机制，主要包括以下几个方面。
  - **过期键删除**　结合惰性删除与定期删除，在回收过期键占用的内存与控制 CPU 开销之间取得平衡。
  - **字典动态缩容**　定期检查字典的空间利用率，在满足缩容条件时主动发起缩容。
  - **渐进式再哈希**　在客户端读写操作之外，利用周期性任务分批推进键值对的迁移。
- [ ] **AOF 持久化**　通过追加写命令记录数据变更，并在服务重启时通过重放命令恢复数据。
- [ ] **LRU 内存淘汰**　当内存使用量达到设定上限时，优先淘汰较长时间未被访问的键。
- [ ] **性能压测**　观察不同并发量及数据规模下的吞吐量与响应延迟。

## 从架构设计入手，阅读 mini-redis 源码

对于习惯了多线程编程的 Java 开发者来说，多个线程同时读写一份共享数据，首先要考虑的便是线程安全问题。

而 mini-redis 为每个客户端连接都分配了一个 goroutine，却没有给底层字典加锁。这是如何做到的呢？

不妨先看看 mini-redis 的整体架构。

![mini-redis 请求处理架构](docs/architecture.svg)

熟悉 Java 并发编程的朋友，应该已经看出了生产者与消费者模型的影子。

- **生产者**　多个 goroutine 并发读取客户端请求，完成 RESP 协议解析。
- **通信通道**　通过 `commandCh` 将解析好的请求交给消费者。
- **消费者**　由同一个 goroutine 串行完成命令的分发与执行。

如此一来，mini-redis 既能并发接收客户端请求，又能避免多个命令同时修改底层数据结构。

如果你是第一次阅读项目源码，不妨沿着图中绿色的 `GET` 指令执行路径，逐步了解各个模块的实现。

### 源码阅读索引

了解了 mini-redis 的整体架构之后，你也可以根据自己感兴趣的模块，直接阅读对应的源码。

| 模块 | 源码文件 | 核心职责 |
| --- | --- | --- |
| 服务启动 | [`main.go`](main.go) | 服务初始化、连接监听、命令消费 |
| 服务端管理 | [`redis.go`](redis.go) | 配置加载、客户端管理、命令注册与分发 |
| 协议解析 | [`client.go`](client.go) | 客户端请求读取与 RESP 协议解析 |
| 网络通信 | [`networking.go`](networking.go) | 响应数据封装与回写 |
| 命令处理 | [`command.go`](command.go) | 命令定义及常用指令实现 |
| 内存数据库 | [`db.go`](db.go) | 键值对存取与过期检查 |
| 对象管理 | [`object.go`](object.go) | Redis 对象创建与编码处理 |
| 字典 | [`dict.go`](dict.go) | 哈希表、动态扩缩容、渐进式再哈希 |
| 整数集合 | [`intset.go`](intset.go) | 整数存储、二分查找与编码升级 |
| 双向链表 | [`adlist.go`](adlist.go) | 链表的基础操作 |
| 列表 | [`t_list.go`](t_list.go) | 列表对象操作 |
| 哈希 | [`t_hash.go`](t_hash.go) | 哈希对象操作 |
| 有序集合 | [`t_zset.go`](t_zset.go) | 跳表实现与有序集合指令 |
| 慢查询日志 | [`slowlog.go`](slowlog.go) | 慢查询记录、查询与清理 |

对于想进一步了解某个数据结构的读者，笔者也建议结合对应的 `*_test.go` 文件一起阅读，尝试通过断点调试，观察数据结构在操作前后的变化。

## 关于 mini-redis 的系列文章

mini-redis 并非一开始就是现在这个样子。

最初，笔者也曾直接使用 Go 内置的 `map` 来存储键值对。随着对 Redis 源码的进一步研究，又陆续动手实现了字典、渐进式再哈希以及动态缩容等功能。

在这个过程中，笔者也将自己的思考、设计思路以及具体的实现过程整理成了系列文章，希望对你有所帮助。

### 值得优先阅读的几篇文章

如果你和笔者一样，对 Redis 底层数据结构的设计尤为感兴趣，那么推荐你优先阅读以下几篇文章。

**一、字典的设计与演进**

- [聊聊我基于 dict 优化 mini-redis 数据性能这件事](https://mp.weixin.qq.com/s/H0M3ZD6o7bu4yiLiyyd9Kw)
- [古法程序员最后的狂欢：用 Go 复刻 Redis 字典缩容，看看内存省在哪儿](https://mp.weixin.qq.com/s/tauoOGrqbx7EeJqWcTpUyg)

**二、整数集合与内存管理**

- [给认知做一次 AI 停电：用 Go 复刻 Redis 整数集合](https://mp.weixin.qq.com/s/pTbQpu8SKmo08_bkaqnuDg)

**三、跳表与有序集合**

- [Go 语言下的 Redis 跳表设计与实现](https://mp.weixin.qq.com/s/9ygqb7399drvkSl-V0zuSA)
- [Go 语言版 Redis 有序集合指令复刻探索](https://mp.weixin.qq.com/s/u46O5HNopskSQtml2MHIow)

### 从零开始实现 mini-redis

如果你也想动手实现一个属于自己的 Redis，不妨先从让服务端响应一条 `PING` 指令开始。

**一、搭建服务端与客户端的通信框架**

从服务端的初始化、客户端连接的建立，到 RESP 协议的解析，先打通一次完整的请求与响应流程。

- [来聊聊我用 Go 手写 Redis 这件事](https://mp.weixin.qq.com/s?__biz=MzkwODYyNTM2MQ==&mid=2247486169&idx=1&sn=9b562eca113fbbe02d07f9ae2ccf0e79&chksm=c0c65e67f7b1d77166b7ff9a7a0403fb02d39ae1a111a73e12f7f1cdc3e79e91b2d116a5908a#rd)
- [mini-redis 如何解析处理客户端请求](https://mp.weixin.qq.com/s?__biz=MzkwODYyNTM2MQ==&mid=2247486258&idx=1&sn=5a1bfffc075881e32cc247d6a76a88fe&chksm=c0c65f8cf7b1d69a91c1a9b3c5d15467e820db886e5e60ba059ccb3861b21d5e57ee8fc9b13d#rd)

**二、逐步实现常用指令**

有了前面的通信框架，接下来便可以着手实现我们日常开发中经常用到的指令了。

- [实现 mini-redis 字符串操作](https://mp.weixin.qq.com/s?__biz=MzkwODYyNTM2MQ==&mid=2247486268&idx=1&sn=003ba535c5a78c88cb4a15859edcfdf5&chksm=c0c65f82f7b1d69406832650746f93de3ef6b3b8a77badcf0f9924e1e052369990b4d233f10f#rd)
- [mini-redis 复刻 Redis 的 INCR 指令](https://mp.weixin.qq.com/s/BwACqJvE8krYA-dglmxrMw)
- [硬核复刻 Redis 底层双向链表核心实现](https://mp.weixin.qq.com/s?__biz=MzkwODYyNTM2MQ==&mid=2247486323&idx=1&sn=70812c54fa782e459d443951c0a39752&chksm=c0c65fcdf7b1d6dbfe783d1d8e11e270fc567921a5e1cdbb699f2bb7a1be5392d9a9c791ee25#rd)
- [聊聊我是如何用 Go 语言实现 Redis 列表操作的](https://mp.weixin.qq.com/s?__biz=MzkwODYyNTM2MQ==&mid=2247486416&idx=1&sn=1f5ad9ad17a80e2cd868ec8e33fb5015&chksm=c0c65f6ef7b1d6788012b590def4654e07153adcb18a7911fe87604f1eee55c1ba58e3c31012#rd)
- [动手复刻 Redis 之 Go 语言下的字典的设计与落地](https://mp.weixin.qq.com/s?__biz=MzkwODYyNTM2MQ==&mid=2247486645&idx=1&sn=23a386c2fab95fbfd11b1b34ac1fbbcc&chksm=c0c6580bf7b1d11dde0655f93ae70265f16e8b693a0165d7b3144d9ac4d4a9d2c472b94b9d14#rd)
- [mini-redis SCAN 指令复刻：自底向上的工程方法论实践](https://mp.weixin.qq.com/s/vlChmUNJ4lmRFIO6Dx98qA)

**三、AI 辅助编程的一些探索**

在复刻 Redis 期间，笔者也尝试过借助 AI 完成功能开发、测试用例设计及功能验收，感兴趣的朋友可以参考以下两篇文章。

- [基于 AI IDE 的 mini-redis 列表操作测试用例设计与功能验收](https://mp.weixin.qq.com/s/fpWU_MgOq-1je5TijtBGHQ)
- [基于 Claude Code 复刻 Redis 慢查询指令实践](https://mp.weixin.qq.com/s/mt19kS8CMijuCukzCDkIxQ)

## 关于我

你好，我是 **sharkchili**，一名资深后端研发工程师。

此前就职于某大厂，担任高级开发工程师，主要负责公司核心业务链路的研发、中间件的维护与优化，也参与过服务治理和实时计算方面的架构优化工作。

得益于这段工作经历，笔者比较擅长中间件的源码分析与性能调优。

平时也喜欢深入研究优秀开源软件的底层实现，从中汲取一些好的设计理念，并将自己的思考与收获整理成文章，希望对你有所帮助。

**📝 我的公众号：写代码的SharkChili**  
在这里，我会分享技术干货、编程思考与开源项目实践。

**🚀 我的开源项目：mini-redis**  
一个用于教学理解的 Redis 精简实现，欢迎 Star & Contribute：  
<https://github.com/shark-ctrl/mini-redis>

**👥 欢迎加入读者群**  
关注公众号，回复 **【加群】** 即可获取联系方式，期待与你交流技术、共同成长！

![image](https://github.com/user-attachments/assets/ed27dbdf-f0da-40b3-bb4e-cf948c4611a3)
