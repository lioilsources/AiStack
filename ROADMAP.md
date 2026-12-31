# ROADMAP — AiStack

AI stack na SPARKu (vLLM/NIM za LiteLLM, Go gateway, gen-queue, audio, spark-broker); Go + Python + compose.

Rozdíl mezi plánem a skutečným stavem k **31. 12. 2026**, ověřeno proti hlavní větvi repa. Co z repa ověřit nejde, je označené „neověřeno“.

## Stav

- Stav: aktivní
- Poslední commit 2026-12-30

## Zbývá

- [ ] Audio: dolaďit poslechem vibe/groove a rozhodnout o LM plánu struktury (`services/audio/NOTES.md`, „Co zbývá ověřit poslechem")
- [ ] Veřejné image API pro ComfyUI a WD14 mimo domácí síť (`PLAN-image-api.md`, stav 2026-10-19; implementace neověřena)
- [ ] Srovnání modelů translate-lean vs qwen36 a běhy Lab/Právník/ToyShaders (`PLAN-model-bench.md`, stav 2026-09-29; neověřeno)
- [ ] Přechod modelů na `nvidia/vllm` image po driveru 595 (`PLAN-vllm-upgrade.md`, 2026-06; neověřeno)
- [ ] Další role swarmu po `swarm-coder` (`Prompts/01-PLAN-swarm.md`, „Roadmapa ostatních rolí"; neověřeno)
- [ ] VL soudce pro FineTuneGallery: alias `judge` (`Prompts/PLAN-vl-judge.md`; kód patří do jiného repa)

## Poznámky

- Pozn.: `PLAN-spark-scheduler.md` je historický, nahradil ho spark-broker (`PLAN-spark-broker.md`).

## Údržba

Po milníku odškrtni hotové, doplň nové a oprav datum. Podrobnosti patří do plánů, tady je jen výtah.
