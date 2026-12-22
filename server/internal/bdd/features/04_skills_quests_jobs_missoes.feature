@onda2 @skills @quests @jobs @missions
Feature: 04 - Skills, Alocacao de Stats, Quests Multi-Objetivo, Job Change e Missoes

  Scenario: Alocacao de BonusStats valida indice 0..5 e saldo disponivel sem queimar pontos
    Given um servidor Wonder World em execucao
    And o cliente "heroi" entrou no mapa 300 como "StatAlloc" usando conta "dummy" classe 1 com 5 bonus_stats
    When o cliente "heroi" envia player.alloc_stat com indice invalido 9
    Then o servidor rejeita a alocacao e mantem 5 bonus_stats inalterados
    When o cliente "heroi" envia player.alloc_stat com indice 0 (STR)
    Then o STR de "heroi" aumenta em 1, bonus_stats cai para 4 e player.stats_update e emitido

  Scenario: Aprendizado de skill valida SID, pre-requisitos e SP suficiente antes de persistir
    Given um servidor Wonder World em execucao
    And o cliente "heroi" entrou no mapa 300 como "SkillLearner" usando conta "dummy" classe 1 com 2 skill_points
    When o cliente "heroi" envia player.alloc_skill para um SID inexistente 99999
    Then o servidor rejeita sem inserir skill fantasma nem gastar skill_points
    When o cliente "heroi" envia player.alloc_skill para uma skill valida da classe Swordsman
    Then a skill sobe para nivel 1, skill_points e descontado e a skill persiste em character_skills

  Scenario: Conjuracao de skill valida skill aprendida, MP suficiente, cooldown server-side e buff TTL
    Given um servidor Wonder World em execucao
    And o cliente "heroi" aprendeu uma skill ativa com custo de MP e cooldown no mapa 300
    When o cliente "heroi" envia player.skill para uma skill nao aprendida
    Then o servidor descarta sem gastar MP nem emitir broadcast
    When o cliente "heroi" conjura a skill aprendida com MP suficiente
    Then o MP e descontado pelo ManaCost da skill e o broadcast player.skill e emitido
    When o cliente "heroi" tenta reconjurar a skill antes do cooldown expirar
    Then o servidor rejeita por cooldown ativo sem descontar MP

  Scenario: Quest multi-objetivo entrega mission_gifts com escolha e impede re-entrega anti-dupe
    Given um servidor Wonder World em execucao
    And o cliente "heroi" possui uma quest multi-objetivo ativa com todos os objetivos concluidos
    When o cliente "heroi" envia quest.complete com choice_index valido
    Then o servidor entrega fixed_items e choose_items[choice_index] com quantidade de mission_gifts.json
    And o status da quest muda atomicamente para "completed"
    When o cliente "heroi" tenta enviar quest.complete novamente para a mesma quest
    Then o servidor rejeita porque status nao e "active" e nenhuma recompensa e duplicada

  Scenario: Job Change classico valida Job1 para Job2 Lv30 e Job2 para Job3 Lv60 no ramo correto
    Given um servidor Wonder World em execucao
    And o cliente "batedor" e um Scout (Job1=4) nivel 30 com a quest de Job2 concluida
    When o cliente "batedor" envia job.change para tier 2 job_id 11 (Archer)
    Then o servidor aprova a promocao para Archer (11) e emite job.changed
    When o personagem "batedor" atinge nivel 60 com a cadeia Faithful Road de Archer concluida
    And envia job.change para tier 3 job_id 19 (Gunslinger) fora do ramo
    Then o servidor rejeita a promocao por incompatibilidade de ramo
    When o cliente "batedor" envia job.change para tier 3 job_id 20 (Ranger)
    Then o servidor aprova a promocao para Ranger (20)

  Scenario: Mission Map instancia sala isolada sem respawn de mobs e destroi ao esvaziar
    Given um servidor Wonder World em execucao
    And o cliente "heroi" atende quest_id_condition para entrar no Mission Map 10
    When o cliente "heroi" entra no portal de Mission Map 10
    Then o servidor cria uma instancia dedicada do mapa 10 com respawn desativado
    And matar um mob na instancia nao agenda respawn apos o tempo normal
    When o cliente "heroi" sai da instancia do Mission Map 10
    Then a instancia vazia e destruida automaticamente sem vazamento de goroutines

  Scenario: Part-Time Mission consome itens requeridos atomicamente e persiste em SQL
    Given um servidor Wonder World em execucao
    And o cliente "heroi" atende o nivel minimo da Part-Time Mission 1 e possui os itens requeridos
    When o cliente "heroi" envia pt_mission.accept e depois pt_mission.complete para a missao 1
    Then os itens requeridos sao consumidos atomicamente e Zed, EXP e recompensas sao entregues
    And a conclusao da Part-Time Mission 1 fica persistida em character_pt_missions
