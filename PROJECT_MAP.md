# Project Map

## Current Repository State

На 2026-04-11 репозиторий содержит backend MVP (Compose, сервисы в `services/`), контракты в `packages/contracts/`, десктоп-тестер в `desktop/`, и документацию:

- `AGENTS.md` — рабочие инструкции для агента.
- `MVP.md` — ранний MVP-документ; частично устарел и не должен считаться источником истины.
- `PROJECT_MAP.md` — карта проекта и целевая структура.
- `ARCHITECTURE.md` — целевая архитектура.
- `CURRENT_STATE.md` — фактическое состояние проекта.
- `CONSTRAINTS.md` — инженерные ограничения и правила изменений.
- `.cursor/plans/1-tech-spec.plan.md` — основной технический план.
- `modules.yaml` / `MODULES.md` — ComfyUI ecosystem support (MVP+): repos, modules, ControlNet provenance.

## Source Of Truth

До появления кода источником истины считаются:

1. `.cursor/plans/1-tech-spec.plan.md`
2. `ARCHITECTURE.md`
3. `CONSTRAINTS.md`
4. `CURRENT_STATE.md`

`MVP.md` можно использовать только как исторический черновик.

## Intended Top-Level Layout

Ниже не текущее содержимое репозитория, а целевая структура, к которой должен прийти проект.

```text
/
├── cmd/
│   └── ai-nft/              # CLI: list/approve/mint (v3.2.1)
├── desktop/                 # Tauri + React: gRPC-клиент для ручного теста MVP (см. DESKTOP_APP.md)
├── apps/
│   ├── web-user/            # пользовательский web-интерфейс
│   ├── web-operator/        # операторская панель
│   └── web-admin/           # административная панель
├── services/
│   ├── gateway/             # внешний API / auth / aggregation
│   ├── orchestration/       # task lifecycle, workflow integration
│   ├── execution-router/    # backend selection, fallback, adapter dispatch
│   ├── metadata/            # assets, tags, annotations, signatures
│   ├── qc/                  # quality control and moderation logic
│   ├── publishing/          # IPFS preparation and publication pipeline
│   └── mint/                # contract interaction and mint lifecycle
├── adapters/
│   ├── self-hosted/         # ComfyUI / local inference adapters
│   └── providers/           # OpenAI / Replicate / Stability adapters
├── packages/
│   ├── domain/              # shared domain types and invariants
│   ├── contracts/           # API schemas / transport contracts
│   └── config/              # shared configuration model
├── packages/web3/            # smart contracts + deploy (Foundry)
├── infrastructure/
│   ├── docker/              # local/dev environments
│   ├── kubernetes/          # cluster manifests
│   └── terraform/           # cloud infrastructure
├── docs/
│   ├── adr/                 # architecture decision records
│   ├── runbooks/            # operational procedures
│   └── api/                 # contract documentation
└── scripts/                 # local automation and developer tooling
```

## Module Boundaries

- `apps/*` не содержат execution-specific logic.
- `execution-router` знает о backend capabilities, но не владеет metadata.
- `metadata` хранит canonical `Asset` и связанные сущности.
- `orchestration` координирует lifecycle, но не реализует provider-specific код.
- `publishing` и `mint` работают поверх уже нормализованных asset data.
- `packages/domain` содержит общую доменную модель и инварианты.

## Planned Service Responsibility Map

| Module | Responsibility |
|---|---|
| `gateway` | внешний API, auth, aggregation |
| `orchestration` | workflows, retries, task state transitions |
| `execution-router` | выбор backend, fallback, normalization boundary |
| `metadata` | canonical asset record, tags, annotations, signatures |
| `qc` | automated/manual quality control rules |
| `publishing` | IPFS/media packaging and publication prep |
| `mint` | blockchain integration and mint execution |

## Notes

- Текущая структура в репозитории пока не реализована.
- Перед созданием директорий и сервисов нужно зафиксировать transport, orchestration stack и основной backend stack.
