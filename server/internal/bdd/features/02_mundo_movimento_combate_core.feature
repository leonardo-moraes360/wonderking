@onda1 @world @combat
Feature: 02 - Mundo, Movimento, Broadcast, Chat, Combate Core, Regen e Drops

  Scenario: Spawns de mapa e comando GM /spawn ancoram em foothold real sem bug X=0
    Given um servidor Wonder World em execucao
    And o cliente "gm" entrou no mapa 300 como "GmSpawn" usando conta "wk3r" classe 1
    When o cliente "gm" move para a posicao X 400 e Y 550
    And o cliente "gm" envia chat "GmSpawn : /spawn 20 2"
    Then o cliente "gm" recebe 2 eventos mob.respawn com X 400 e Y positivo
    And o cliente "gm" recebe um aviso de nivel "gm"
    When o cliente "gm" envia chat "GmSpawn : /killall"
    Then o cliente "gm" recebe 2 eventos mob.die
    And o cliente "gm" recebe um aviso de nivel "gm" contendo "2"
    When o cliente "gm" muda para o mapa 301
    Then todos os 9 NPCs do mapa 301 possuem coordenadas X e Y positivas

  Scenario: Broadcast entre dois clientes cobre presenca, movimento, dash duplo, NPC unicast e saida
    Given um servidor Wonder World em execucao
    And o cliente "obs" entrou no mapa 300 como "GmObserver" usando conta "wk3r" classe 1
    When o cliente "ator" entrou no mapa 300 como "DummyHero" usando conta "dummy" classe 1
    Then o cliente "obs" recebe player.appear de "DummyHero"
    And o snapshot de "ator" lista "GmObserver" presente no mapa
    When o cliente "ator" move para a posicao X 350 e Y 606
    Then o cliente "obs" recebe player.move de "ator" na posicao X 350
    And o cliente "ator" nao recebe nenhuma mensagem em 100ms
    When o cliente "ator" faz dash para a posicao X 520 e Y 606
    Then o cliente "obs" recebe player.dash seguido de player.move na posicao X 520
    When o cliente "obs" muda para o mapa 301
    And o cliente "ator" muda para o mapa 301
    And o cliente "obs" consome player.appear de "DummyHero"
    And o cliente "ator" conversa com o NPC 16
    Then o cliente "ator" recebe dialogo do NPC 16 chamado "Mooke"
    And o cliente "obs" nao recebe nenhuma mensagem em 150ms
    When o cliente "ator" desconecta
    Then o cliente "obs" recebe player.leave de "ator"

  Scenario: Anti-spoofing descarta acoes com InGameID alheio e nick falsificado no chat
    Given um servidor Wonder World em execucao
    And o cliente "gm" entrou no mapa 300 como "RealGM" usando conta "wk3r" classe 1
    And o cliente "ator" entrou no mapa 300 como "PlayerB" usando conta "dummy" classe 3
    And o cliente "gm" consome player.appear de "PlayerB"
    When o cliente "ator" envia acoes forjando o InGameID de "gm":
      | acao          |
      | player.move   |
      | player.jump   |
      | player.dash   |
      | player.attack |
    Then o cliente "gm" nao recebe nenhuma mensagem em 150ms
    And o cliente "ator" nao recebe nenhuma mensagem em 100ms
    And a posicao autoritativa de "ator" no mapa 300 permanece inalterada
    When o cliente "ator" move legitimamente para a posicao X 420 e Y 606
    Then o cliente "gm" recebe player.move de "ator" na posicao X 420
    When o cliente "ator" envia chat "RealGM : eu sou o GM!"
    Then o cliente "gm" nao recebe nenhuma mensagem em 150ms
    And o cliente "ator" nao recebe nenhuma mensagem em 100ms

  Scenario: Chat exige separador exato " : ", retransmite comando desconhecido e aplica RBAC GM
    Given um servidor Wonder World em execucao
    And o cliente "gm" entrou no mapa 300 como "GmChat" usando conta "wk3r" classe 1
    And o cliente "player" entrou no mapa 300 como "PlayerChat" usando conta "dummy" classe 1
    And o cliente "gm" consome player.appear de "PlayerChat"
    When o cliente "player" envia chat "Mensagem sem separador"
    And o cliente "player" envia chat "PlayerChat :"
    Then o cliente "gm" nao recebe nenhuma mensagem em 150ms
    And o cliente "player" nao recebe nenhuma mensagem em 100ms
    When o cliente "player" envia chat "playerchat : Ola Elgale!"
    Then os clientes "gm" e "player" recebem chat de "PlayerChat" com texto "playerchat : Ola Elgale!"
    When o cliente "player" envia chat "PlayerChat : /emote_desconhecido"
    Then os clientes "gm" e "player" recebem chat de "PlayerChat" com texto "PlayerChat : /emote_desconhecido"
    When o cliente "player" envia chat "PlayerChat : /ents"
    Then o cliente "player" recebe um aviso de nivel "warn"
    And o cliente "gm" nao recebe nenhuma mensagem em 150ms
    When o cliente "gm" envia chat "GmChat : /ents"
    Then o cliente "gm" recebe um aviso de nivel "gm" contendo "PlayerChat"
    And o cliente "player" nao recebe nenhuma mensagem em 150ms

  Scenario: Formulas canonicas, level-up (+5 BonusStats / +2 SP) e curva EXP 1x por delta de nivel
    Given um servidor Wonder World em execucao com RespawnOverride de 80ms
    And o cliente "heroi" esta autenticado no lobby como "dummy" no canal 1 do mundo 1
    Then a criacao das classes canonicas inicializa stats, MaxHP, MaxMP e MaxExp exatos:
      | slot | nome     | classe |
      | 0    | SwordCan | 1      |
      | 1    | MageCan  | 2      |
      | 2    | ThiefCan | 3      |
    When o cliente "heroi" seleciona e entra no mundo com "SwordCan" no slot 0
    And o cliente "heroi" muda para o mapa 301
    And o personagem "heroi" sofre 40 de dano no mapa 301
    And o personagem "heroi" recebe 21 de EXP autoritativo no mapa 301
    Then o cliente "heroi" recebe player.exp no nivel 3 com exp 0, max_exp 30 e leveled_up verdadeiro
    And o personagem "heroi" no mapa 301 possui 10 bonus_stats, 4 skill_points e HP e MP em 100%
    Then ao matar Espantalho Lv 1 a curva EXP 1x por delta entrega exatamente:
      | nivel_jogador | exp_esperada |
      | 3             | 10           |
      | 10            | 8            |
      | 12            | 5            |
      | 20            | 2            |

  Scenario: Regen HP/MP em pe (25s/30s) vs Rest SID 41 (5s/8s) e expiracao deterministica de buff TTL
    Given um servidor Wonder World em execucao
    And o cliente "heroi" entrou no mapa 300 como "RegenHero" usando conta "dummy" classe 1
    When o personagem "heroi" sofre 60 de dano no mapa 300
    And registro o relogio base e o HP inicial de "heroi" no mapa 300
    And avanco o tick deterministico do mapa 300 em 20s
    Then o HP de "heroi" no mapa 300 continua igual ao HP inicial
    When avanco o tick deterministico do mapa 300 em 26s
    Then o HP de "heroi" no mapa 300 aumentou exatamente um tick de regen
    When aplico o buff Rest SID 41 em "heroi" no mapa 300 em 26s
    And avanco o tick deterministico do mapa 300 em 31s
    Then o HP de "heroi" no mapa 300 aumentou mais um tick de regen acelerado
    When o cliente "heroi" move para a posicao X 220 e Y 606
    Then o buff Rest SID 41 de "heroi" no mapa 300 foi interrompido
    When aplico um buff temporario VitalityBoost de 50 MaxHP por 100ms em "heroi" no mapa 300
    Then o MaxHP de "heroi" no mapa 300 aumentou em 50
    When avanco o tick deterministico do mapa 300 em 200ms apos o buff temporario
    Then o buff temporario de "heroi" no mapa 300 expirou e o MaxHP voltou ao valor base

  Scenario: Morte limpa Target dos mobs e revive autoritativo usa exclusivamente RespawnMapID
    Given um servidor Wonder World em execucao com RespawnOverride de 80ms
    And o cliente "heroi" entrou no mapa 300 como "MortalHero" usando conta "dummy" classe 1
    Then tentar reviver "heroi" enquanto vivo falha com ErrPlayerNotDead
    When o personagem "heroi" sofre 9999 de dano no mapa 300
    Then o cliente "heroi" recebe um aviso de morte
    When o servidor executa RevivePlayer para "heroi"
    Then "heroi" revive no mapa 300 com HP e MP em 100% e coordenadas positivas
    When o cliente "heroi" muda para o mapa 301
    And o cliente "heroi" ataca um Espantalho no mapa 301 uma vez
    Then o Espantalho atacado tem "heroi" como Target
    When o personagem "heroi" sofre 9999 de dano no mapa 301
    Then o cliente "heroi" recebe um aviso de morte
    And o Target do Espantalho atacado foi limpo para 0
    When o servidor executa RevivePlayer para "heroi"
    Then "heroi" revive no mapa 301 com HP e MP em 100% e coordenadas positivas
    When o cliente "heroi" mata o Espantalho atacado e aguarda respawn
    Then o Espantalho renasce ancorado em foothold com X positivo, Y 671 e Target 0

  Scenario: Drops no chao aplicam TTRO 30s, distancia <= 160px, remocao atomica e TTL 90s
    Given um servidor Wonder World em execucao
    And o cliente "dono" entrou no mapa 300 como "LootOwner" usando conta "wk3r" classe 1
    And o cliente "outro" entrou no mapa 300 como "LootOther" usando conta "dummy" classe 3
    And o cliente "dono" consome player.appear de "LootOther"
    When o servidor spawna drop do item 380 quantidade 5 em X 200 e Y 606 pertencente a "dono" no instante t0
    And o cliente "outro" move para a posicao X 205 e Y 606
    And o cliente "dono" move para a posicao X 1200 e Y 606
    Then "outro" nao pode coletar o drop em t0+10s por ErrDropOwnedByOther
    And "dono" nao pode coletar o drop em t0+10s por ErrDropTooFar
    When "outro" coleta o drop em t0+31s
    Then a coleta retorna item 380 quantidade 5 e o inventario de "outro" contem item 380 quantidade 5
    And tentar coletar o mesmo drop novamente em t0+32s falha com ErrDropNotFound
    When o servidor spawna drop do item 381 quantidade 3 em X 200 e Y 606 pertencente a "dono" no instante t0
    And avanco o tick deterministico do mapa 300 para t0+89s
    Then o mapa 300 ainda possui 1 drop no chao
    When avanco o tick deterministico do mapa 300 para t0+91s
    Then o mapa 300 possui 0 drops no chao
