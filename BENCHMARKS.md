# Gin Benchmark Report

**Machine:** Apple M3
**OS:** macOS (Darwin 27.3.0), arm64
**Date:** January 2nd, 2027
**Gin Version:** v1.13.0
**Go Version:** 1.27.3 darwin/arm64
**Source:** [Go HTTP Router Benchmark](https://github.com/gin-gonic/go-http-routing-benchmark) ([raw output](https://github.com/gin-gonic/go-http-routing-benchmark/blob/12b67e405420b02bcfe19bfaa66dc9f0342bd6a3/results/apple-m3-go1.27.3.txt))

---

## Table of Contents

- [Methodology](#methodology)
- [Summary](#summary)
- [Memory Consumption](#memory-consumption)
- [Benchmark Results](#benchmark-results)
  - [GitHub API (203 routes)](#github-api-203-routes)
  - [Google+ API (13 routes)](#google-api-13-routes)
  - [Parse API (26 routes)](#parse-api-26-routes)
  - [Static Routes (157 routes)](#static-routes-157-routes)
- [Micro Benchmarks](#micro-benchmarks)
  - [Single Param](#single-param)
  - [5 Params](#5-params)
  - [20 Params](#20-params)
  - [Param Write](#param-write)

---

## Methodology

Each value is the median of 10 interleaved 100 ms runs, each in its own process. To reproduce the results, run `./bench.sh` in the [benchmark repository](https://github.com/gin-gonic/go-http-routing-benchmark).

| Router       | Version                    |
| :----------- | :------------------------- |
| Beego        | v2.3.10                    |
| Chi          | v5.5.0                     |
| Echo         | v5.5.0                     |
| Fiber        | v3.8.0                     |
| Gin          | v1.13.0                    |
| GoRestful    | v3.14.0                    |
| HttpRouter   | v1.3.0                     |
| HttpServeMux | Go 1.27.3 standard library |

> These results are not directly comparable with earlier versions of this report: the machine, Go version, router versions, and benchmark method have all changed. BunRouter, HttpTreeMux, Macaron, Goji v2, and GorillaMux are no longer part of the benchmark suite.

---

## Summary

The table below ranks all routers by **GitHub API throughput** (203 routes, all methods), which best represents real-world routing workloads. _Lower ns/op is better._

| Rank | Router         |   ns/op | vs. fastest |      B/op | allocs/op |     Zero-alloc     |
| :--: | :------------- | ------: | ----------: | --------: | --------: | :----------------: |
|  1   | **Gin**        |  11,927 |        1.0x |         0 |         0 | :white_check_mark: |
|  2   | **HttpRouter** |  15,169 |        1.3x |    13,792 |       167 |                    |
|  3   | **Echo**       |  18,600 |        1.6x |         0 |         0 | :white_check_mark: |
|  4   | Fiber †        |  24,884 |        2.1x |         0 |         0 | :white_check_mark: |
|  5   | HttpServeMux   |  43,565 |        3.7x |     9,744 |       337 |                    |
|  6   | Chi            |  95,098 |        8.0x |   130,824 |       740 |                    |
|  7   | Beego          | 172,038 |       14.4x |    88,296 |       884 |                    |
|  8   | GoRestful      | 830,572 |       69.6x | 1,008,529 |     3,009 |                    |

**Key takeaways:**

- **Gin** is the fastest router on all three API workloads (GitHub, Google+, and Parse), routing the full GitHub API in ~12 us with zero heap allocations.
- **HttpRouter** is the fastest on static routes. On the GitHub API it follows Gin at ~15 us, with 1 alloc per parameterized route (167 allocs for 203 routes).
- **Echo** and **Fiber** are also allocation-free, at ~19 us and ~25 us.
- **HttpServeMux**, the standard library's `http.ServeMux`, takes 3.7x as long as Gin but less than half as long as Chi.
- **Chi** and **Beego** take 8x and 14x as long as Gin, and both allocate on every request.
- **GoRestful** is feature-rich but takes 70x as long as Gin, making it less suitable for latency-sensitive applications.

> **† Fiber caveat:** Fiber runs on fasthttp instead of `net/http`, so it uses its own benchmark loop. Requests are parsed before timing starts, as in the `net/http` benchmarks, but each iteration also resets the response body. Only routing and the handler are measured, not connection handling or HTTP parsing, so small differences from the other routers should not be over-interpreted.

---

## Memory Consumption

Heap memory retained after loading the routing structure (lower is better). Sorted by bytes ascending.

### Static Routes: 157

| Router           |      Bytes |
| :--------------- | ---------: |
| **HttpRouter**   | **21,704** |
| **Gin**          | **34,432** |
| **HttpServeMux** | **76,104** |
| Chi              |     83,184 |
| Beego            |     95,832 |
| Echo             |    126,168 |
| Fiber            |    186,904 |
| GoRestful        |    836,208 |

### GitHub API Routes: 203

| Router         |      Bytes |
| :------------- | ---------: |
| **HttpRouter** | **37,096** |
| **Gin**        | **58,864** |
| **Chi**        | **94,912** |
| HttpServeMux   |    114,616 |
| Beego          |    143,736 |
| Echo           |    152,896 |
| Fiber          |    273,792 |
| GoRestful      |    949,672 |

### Google+ API Routes: 13

| Router           |     Bytes |
| :--------------- | --------: |
| **HttpRouter**   | **2,800** |
| **Gin**          | **4,600** |
| **HttpServeMux** | **7,728** |
| Chi              |     8,032 |
| Beego            |    10,400 |
| Echo             |    12,144 |
| Fiber            |    25,464 |
| GoRestful        |    69,520 |

### Parse API Routes: 26

| Router         |     Bytes |
| :------------- | --------: |
| **HttpRouter** | **5,048** |
| **Gin**        | **7,920** |
| **Chi**        | **9,680** |
| HttpServeMux   |    14,248 |
| Echo           |    16,592 |
| Beego          |    19,200 |
| Fiber          |    34,000 |
| GoRestful      |    76,808 |

---

## Benchmark Results

### GitHub API (203 routes)

Routing all 203 GitHub API endpoints per operation.

| Rank | Router         |   ns/op | vs. fastest |      B/op | allocs/op |
| :--: | :------------- | ------: | ----------: | --------: | --------: |
|  1   | **Gin**        |  11,927 |        1.0x |         0 |         0 |
|  2   | **HttpRouter** |  15,169 |        1.3x |    13,792 |       167 |
|  3   | **Echo**       |  18,600 |        1.6x |         0 |         0 |
|  4   | Fiber †        |  24,884 |        2.1x |         0 |         0 |
|  5   | HttpServeMux   |  43,565 |        3.7x |     9,744 |       337 |
|  6   | Chi            |  95,098 |        8.0x |   130,824 |       740 |
|  7   | Beego          | 172,038 |       14.4x |    88,296 |       884 |
|  8   | GoRestful      | 830,572 |       69.6x | 1,008,529 |     3,009 |

### Google+ API (13 routes)

Routing all 13 Google+ API endpoints per operation.

| Rank | Router         |  ns/op | vs. fastest |   B/op | allocs/op |
| :--: | :------------- | -----: | ----------: | -----: | --------: |
|  1   | **Gin**        |  528.8 |        1.0x |      0 |         0 |
|  2   | **HttpRouter** |  648.0 |        1.2x |    640 |        11 |
|  3   | **Echo**       |  762.1 |        1.4x |      0 |         0 |
|  4   | Fiber †        |  923.5 |        1.7x |      0 |         0 |
|  5   | HttpServeMux   |  2,026 |        3.8x |    336 |        16 |
|  6   | Chi            |  4,884 |        9.2x |  8,480 |        48 |
|  7   | Beego          |  9,156 |       17.3x |  5,280 |        54 |
|  8   | GoRestful      | 21,222 |       40.1x | 60,800 |       193 |

### Parse API (26 routes)

Routing all 26 Parse API endpoints per operation.

| Rank | Router         |  ns/op | vs. fastest |    B/op | allocs/op |
| :--: | :------------- | -----: | ----------: | ------: | --------: |
|  1   | **Gin**        |  915.5 |        1.0x |       0 |         0 |
|  2   | **HttpRouter** |  955.0 |        1.0x |     640 |        16 |
|  3   | **Echo**       |  1,401 |        1.5x |       0 |         0 |
|  4   | Fiber †        |  1,564 |        1.7x |       0 |         0 |
|  5   | HttpServeMux   |  3,266 |        3.6x |     352 |        19 |
|  6   | Chi            |  8,924 |        9.7x |  14,944 |        84 |
|  7   | Beego          | 17,381 |       19.0x |  11,376 |       121 |
|  8   | GoRestful      | 50,703 |       55.4x | 131,800 |       380 |

### Static Routes (157 routes)

Routing all 157 static routes per operation.

| Rank | Router         |   ns/op | vs. fastest |    B/op | allocs/op |
| :--: | :------------- | ------: | ----------: | ------: | --------: |
|  1   | **HttpRouter** |   5,002 |        1.0x |       0 |         0 |
|  2   | **Gin**        |   6,996 |        1.4x |       0 |         0 |
|  3   | **Echo**       |  10,781 |        2.2x |       0 |         0 |
|  4   | Fiber †        |  12,481 |        2.5x |       0 |         0 |
|  5   | HttpServeMux   |  16,034 |        3.2x |       0 |         0 |
|  6   | Chi            |  44,149 |        8.8x |  57,779 |       314 |
|  7   | Beego          |  96,672 |       19.3x |  60,117 |       627 |
|  8   | GoRestful      | 452,494 |       90.5x | 677,825 |     2,193 |

---

## Micro Benchmarks

### Single Param

Route: `/user/:name` — Request: `GET /user/gordon`

| Rank | Router         | ns/op | vs. fastest |  B/op | allocs/op |
| :--: | :------------- | ----: | ----------: | ----: | --------: |
|  1   | **Gin**        | 26.16 |        1.0x |     0 |         0 |
|  2   | **HttpRouter** | 34.41 |        1.3x |    32 |         1 |
|  3   | **Echo**       | 37.47 |        1.4x |     0 |         0 |
|  4   | Fiber †        | 45.37 |        1.7x |     0 |         0 |
|  5   | HttpServeMux   | 93.24 |        3.6x |    16 |         1 |
|  6   | Chi            | 310.5 |       11.9x |   704 |         4 |
|  7   | Beego          | 518.5 |       19.8x |   384 |         4 |
|  8   | GoRestful      | 1,366 |       52.2x | 4,600 |        15 |

### 5 Params

Route: `/:a/:b/:c/:d/:e` — Request: `GET /test/test/test/test/test`

| Rank | Router       | ns/op | vs. fastest |  B/op | allocs/op |
| :--: | :----------- | ----: | ----------: | ----: | --------: |
|  1   | **Gin**      | 48.86 |        1.0x |     0 |         0 |
|  2   | **Echo**     | 74.95 |        1.5x |     0 |         0 |
|  3   | **Fiber** †  | 85.19 |        1.7x |     0 |         0 |
|  4   | HttpRouter   | 92.32 |        1.9x |   160 |         1 |
|  5   | HttpServeMux | 270.4 |        5.5x |   240 |         4 |
|  6   | Chi          | 531.5 |       10.9x |   704 |         4 |
|  7   | Beego        | 853.6 |       17.5x |   432 |         4 |
|  8   | GoRestful    | 1,586 |       32.5x | 4,712 |        15 |

### 20 Params

Route: `/:a/:b/.../:t` (20 segments) — Request: `GET /a/b/.../t`

| Rank | Router       | ns/op | vs. fastest |  B/op | allocs/op |
| :--: | :----------- | ----: | ----------: | ----: | --------: |
|  1   | **Gin**      | 142.4 |        1.0x |     0 |         0 |
|  2   | **Echo**     | 239.5 |        1.7x |     0 |         0 |
|  3   | **Fiber** †  | 253.8 |        1.8x |     0 |         0 |
|  4   | HttpRouter   | 283.8 |        2.0x |   704 |         1 |
|  5   | HttpServeMux | 718.5 |        5.0x | 1,008 |         6 |
|  6   | Chi          | 2,234 |       15.7x | 2,504 |         9 |
|  7   | GoRestful    | 3,154 |       22.2x | 7,008 |        20 |
|  8   | Beego        | 3,449 |       24.2x |   672 |         4 |

### Param Write

Route: `/user/:name` with response write — Request: `GET /user/gordon`

| Rank | Router         | ns/op | vs. fastest |  B/op | allocs/op |
| :--: | :------------- | ----: | ----------: | ----: | --------: |
|  1   | **HttpRouter** | 38.80 |        1.0x |    32 |         1 |
|  2   | **Gin**        | 42.80 |        1.1x |     0 |         0 |
|  3   | **Fiber** †    | 63.81 |        1.6x |     0 |         0 |
|  4   | Echo           | 67.34 |        1.7x |     8 |         1 |
|  5   | HttpServeMux   | 99.00 |        2.6x |    16 |         1 |
|  6   | Chi            | 322.1 |        8.3x |   704 |         4 |
|  7   | Beego          | 536.2 |       13.8x |   392 |         5 |
|  8   | GoRestful      | 1,366 |       35.2x | 4,608 |        16 |

> The order of the top two is not conclusive: according to the benchmark repository, Gin speeds up from about 42 ns to 34 ns once this benchmark has run for about a second, which the 100 ms runs do not reach.
