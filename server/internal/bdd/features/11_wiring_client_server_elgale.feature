@wiring @elgale
Feature: 11 - Wiring E2E Servidor Go <-> Client Godot (MonsterBook A/B/C, Quickslots, IA de Mob, Warper/MapMeta e Fluxo Elgale)

  @monsterbook
  Scenario: MonsterBook persiste cartas A/B/C em character_monsterbook_cards, sobrevive a restart e aplica bonus passivo em DerivedStats
    Given um servidor Wonder World em execucao
    And o cliente wiring "colecionador" entrou no mapa 302 com as cartas A/B/C do Puma Amarelo (4480, 4481, 4482) e a carta Cash proibida 4506
    When "colecionador" registra o baseline de DerivedStats e tenta usar a carta Cash proibida 4506 via inventory.use
    Then o servidor rejeita a carta Cash proibida 4506 sem alterar o Livro de Monstros
    When "colecionador" usa as cartas A (4480), B (4481) e C (4482) do Puma Amarelo via inventory.use
    Then o servidor persiste as 3 cartas em character_monsterbook_cards e emite monsterbook.state com cards_collected, registered_cards e passive_bonus
    And o servidor emite player.stats_update refletindo o aumento efetivo de DerivedStats pelo bonus passivo do MonsterBook
    When o servidor e reiniciado mantendo o mesmo banco SQLite WAL para validacao de wiring
    And "colecionador" reconecta no mundo e consulta monsterbook.list
    Then o monsterbook.state pos-restart preserva cards_collected, registered_cards e passive_bonus do Puma Amarelo 21
    And os DerivedStats de "colecionador" pos-restart mantem o bonus passivo aplicado

  @quickslots
  Scenario: Quickslots A/S/D/F validam item, skill, limpeza e anti-P2W, persistem em SQLite WAL e retornam no world.snapshot pos-restart
    Given um servidor Wonder World em execucao
    And o cliente wiring "aventureiro" entrou no mapa 303 para configurar quickslots A/S/D/F
    When "aventureiro" configura o quickslot 0 com item 380, o quickslot 1 com skill 1 e o quickslot 2 com item 432 via player.set_quickslot
    Then o servidor confirma os 3 quickslots em player.quickslots_update
    When "aventureiro" tenta configurar um slot invalido (4) e um item P2W excluido (4352) via player.set_quickslot
    Then o servidor rejeita ambas as configuracoes invalidas sem corromper os quickslots salvos
    When "aventureiro" limpa o quickslot 2 via player.set_quickslot com kind vazio
    Then o servidor remove o quickslot 2 mantendo apenas os slots 0 e 1 em player.quickslots_update
    When o servidor e reiniciado mantendo o mesmo banco SQLite WAL para validacao de wiring
    And "aventureiro" reconecta no mundo recebendo world.snapshot
    Then o world.snapshot de "aventureiro" devolve exatamente os quickslots persistidos nos slots 0 (item 380) e 1 (skill 1)

  @combat @mob_ai
  Scenario: Mob hostil no mapa 302 persegue, ataca interrompendo Rest SID 41, mata jogador com player.death e player.revive revive via RespawnMapID
    Given um servidor Wonder World em execucao
    And o cliente wiring "desafiante" entrou no mapa 302 proximo a um Puma Amarelo hostil (21) com HP reduzido para teste de combate
    When "desafiante" entra em descanso via player.rest (SID 41)
    Then "desafiante" recebe player.buff_update confirmando Rest SID 41 ativo
    When avanco ticks deterministicos de combate no mapa 302 ate o Puma Amarelo 21 se mover, atacar e derrotar "desafiante"
    Then "desafiante" recebeu mob.move valido ancorado em foothold e mob.attack autoritativo interrompendo Rest SID 41
    And "desafiante" recebeu player.death com RespawnMapID autoritativo e o Puma Amarelo limpou seu target sem continuar atacando
    When "desafiante" envia player.revive via WebSocket
    Then o servidor revive "desafiante" autoritativamente no RespawnMapID com HP e MP cheios em player.revived
    And o Espantalho 20 no mapa 301 permanece 100% passivo sem emitir mob.attack

  @warper @maps
  Scenario: Warper Wapi 442 expoe warper_routes no npc.dialog e warper.use retorna map_meta completo para mapas 304+
    Given um servidor Wonder World em execucao
    And o cliente wiring "viajante" entrou no mapa 303 com 2000 Zed para usar o Warper Wapi 442
    When "viajante" fala com o NPC Warper Wapi 442 no mapa 303 via npc.talk
    Then o npc.dialog retornado contem warper_routes autoritativas incluindo destino 316 (Dioraf Bridge)
    When "viajante" usa warper.use no NPC 442 para a rota do mapa 316
    Then o servidor debita o Zed da tarifa e retorna map.changed com map_meta completo (nome, bounds, respawn_map_id, footholds, portais e NPCs) para o mapa 316

  @elgale @quests @shop
  Scenario: Fluxo E2E de Elgale (302 -> 303) executa quests #3, #3021, #8, #9 e compra/venda em lojas NPC de Elgale com persistencia ACID
    Given um servidor Wonder World em execucao
    And o cliente wiring "heroi_elgale" entrou no mapa 302 com 5000 Zed para completar o fluxo de Elgale
    When "heroi_elgale" completa a quest #3 de Robby (524) comprando a pocao 4413 na loja de Jena (529)
    Then a quest #3 e concluida com recompensas ACID em Zed, EXP e 10x item 382
    When "heroi_elgale" aceita a quest #3021 de Aru (18), derrota 3 Pumas Amarelos (21) e entrega em Aru (18)
    Then a quest #3021 e concluida com recompensas ACID em Zed, EXP, 5x item 380 e 3x item 432
    When "heroi_elgale" viaja para a Vila de Elgale (303) e conclui a quest #8 (Draff 13 -> Dozer 537) e a quest #9 (Picareta 436 de Dozer 537)
    Then as quests #8 e #9 sao concluidas com recompensas ACID
    When "heroi_elgale" compra e vende itens em lojas NPC da Vila de Elgale (303) com verificacao de Zed
    And o servidor e reiniciado mantendo o mesmo banco SQLite WAL para validacao de wiring
    And "heroi_elgale" reconecta no mundo
    Then todas as quests (#3, #3021, #8, #9), saldo Zed e inventario de "heroi_elgale" permanecem persistidos ACID apos o restart
