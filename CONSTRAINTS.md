# Constraints

## Non-Negotiable

- Проект строится вокруг сменяемого execution layer, а не вокруг одного provider.
- Для любого результата generation должен существовать единый canonical `Asset`.
- UI и внешние product flows не должны зависеть от типа execution backend.
- Metadata, QC, publishing и mint не должны дублироваться отдельно под каждый backend.
- Provider-specific интеграции допускаются только через адаптеры и явные boundary contracts.
- До фиксации ключевых архитектурных решений код не должен опережать спецификацию.

## Scope Discipline

- Не расширять MVP до full-scale marketplace платформы без отдельного решения.
- Не включать production-scale multi-region и сложный billing в базовый MVP по умолчанию.
- Не считать исторический `MVP.md` источником истины, если он противоречит актуальному плану.

## Architecture Constraints

- Execution Router отвечает только за dispatch, policy, fallback и normalization boundary.
- Canonical asset data должны принадлежать metadata layer.
- Publish/mint работают только поверх уже нормализованного asset state.
- Long-running процессы должны быть описаны через явную orchestration model.
- Все state transitions должны быть идемпотентны или иметь формально описанную стратегию повторов.

## Data Constraints

- У `Asset` обязаны быть provenance fields.
- Tags, annotations и signatures должны быть трассируемы по автору и времени.
- Versioning для значимых изменений metadata должен быть предусмотрен до начала реализации.
- Storage model должен отделять binary content от canonical metadata.

## Security Constraints

- Секреты и API keys нельзя хранить в репозитории.
- Доступ к административным и операторским функциям должен быть разделён.
- Mint и publish действия должны быть аудируемы.
- Provenance и ownership данные не должны теряться при переходе между слоями системы.

## Change Policy

- Изменения доменной модели сначала отражаются в документации и контрактах, потом в коде.
- Добавление нового execution backend не должно требовать изменения пользовательского сценария.
- Изменения архитектурного уровня должны сопровождаться явной фиксацией решения в документации.
