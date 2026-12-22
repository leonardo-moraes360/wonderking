@onda1 @auth
Feature: 01 - Autenticacao, Sessao, Tickets Single-Use e FSM

  Scenario: Hash Argon2i canonico aceita senha correta e rejeita hash vazio ou malformado
    Given um salt Argon2i valido "wk-bdd-salt-01" e a senha "segredo_wk"
    When gero o hash Argon2i canonico para essa senha
    Then a verificacao Argon2i aceita a senha "segredo_wk"
    And a verificacao Argon2i rejeita a senha "errada"
    And a verificacao Argon2i rejeita os hashes invalidos:
      | hash                               |
      | <vazio>                            |
      | <espacos>                          |
      | abcd1234                           |
      | zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz   |
      | 0000000000000000000000000000000000 |

  Scenario: Login WebSocket valida conta inexistente, senha incorreta e sucesso com flag GM
    Given um servidor Wonder World em execucao
    When o cliente "visitante" tenta login com usuario "naoexiste" e senha "123"
    Then o cliente "visitante" recebe erro de autenticacao codigo 1 e motivo "account_not_exist"
    When o cliente "visitante" tenta login com usuario "dummy" e senha "errada"
    Then o cliente "visitante" recebe erro de autenticacao codigo 2 e motivo "wrong_password"
    When o cliente "visitante" faz login com usuario "dummy" e senha "dummy"
    Then o cliente "visitante" recebe login aprovado com usuario "dummy" e is_gm falso
    When o cliente "gm" faz login com usuario "wk3r" e senha "wk3r"
    Then o cliente "gm" recebe login aprovado com usuario "wk3r" e is_gm verdadeiro

  Scenario: Ticket de sessao CSPRNG e single-use e expira por TTL
    Given um servidor Wonder World em execucao com TicketTTL de 80ms
    And o cliente "jogador" esta autenticado no lobby como "dummy" no canal 1 do mundo 1
    And o cliente "jogador" criou o personagem "HeroAlpha" no slot 0 da classe 1
    And o cliente "jogador" criou o personagem "HeroBeta" no slot 1 da classe 2
    When o cliente "jogador" tenta entrar no mundo com "HeroAlpha" sem selecionar personagem
    Then o cliente "jogador" recebe um aviso de nivel "warn"
    When o cliente "jogador" seleciona o personagem "HeroAlpha" no slot 0
    Then o TicketStore possui 1 ticket ativo
    When o cliente "jogador" tenta entrar no mundo com "HeroBeta" divergente do ticket
    Then o cliente "jogador" recebe um aviso de nivel "warn"
    And o TicketStore possui 0 tickets ativos
    When o cliente "jogador" tenta entrar no mundo com "HeroAlpha" reutilizando o ticket consumido
    Then o cliente "jogador" recebe um aviso de nivel "warn"
    When o cliente "jogador" seleciona o personagem "HeroAlpha" no slot 0
    And aguardo 130ms para expiracao do ticket
    And o cliente "jogador" tenta entrar no mundo com "HeroAlpha" com ticket expirado
    Then o cliente "jogador" recebe um aviso de nivel "warn"
    When o cliente "jogador" seleciona o personagem "HeroAlpha" no slot 0
    And o cliente "jogador" entra no mundo com "HeroAlpha"
    Then o cliente "jogador" recebe snapshot no mapa 300 como "HeroAlpha"
    And o TicketStore possui 0 tickets ativos

  Scenario: FSM de sessao bloqueia mensagens fora de fase em Unauth, Lobby e InGame
    Given um servidor Wonder World em execucao
    And o cliente "obs" entrou no mapa 300 como "ObsGM" usando conta "wk3r" classe 1
    When o cliente "intruso" conecta sem autenticar
    And o cliente "intruso" envia "channel.list" fora de fase
    Then o cliente "intruso" recebe erro de autenticacao motivo "not_authenticated"
    When o cliente "intruso" envia "char.create" fora de fase para "NoAuth"
    Then a criacao de personagem de "intruso" e rejeitada
    When o cliente "intruso" envia mensagens de jogo fora de fase:
      | tipo        |
      | player.move |
      | mob.damage  |
      | chat.send   |
      | map.change  |
    Then o cliente "intruso" recebeu avisos "warn" para todas as mensagens fora de fase
    And o cliente "obs" nao recebe nenhuma mensagem em 120ms
    When o cliente "intruso" faz login com usuario "dummy" e senha "dummy"
    Then o cliente "intruso" recebe login aprovado com usuario "dummy" e is_gm falso
    When o cliente "intruso" tenta login novamente com usuario "dummy" e senha "dummy"
    Then o cliente "intruso" recebe erro de autenticacao motivo "already_authenticated"
    When o cliente "intruso" envia mensagens de jogo fora de fase:
      | tipo          |
      | player.move   |
      | player.attack |
      | chat.send     |
      | map.change    |
    Then o cliente "intruso" recebeu avisos "warn" para todas as mensagens fora de fase
    And o cliente "obs" nao recebe nenhuma mensagem em 120ms
    When o cliente "intruso" entra no mapa 300 como "HeroFSM" na sessao atual classe 1
    And o cliente "intruso" tenta entrar no mundo novamente com "HeroFSM"
    Then o cliente "intruso" recebe um aviso de nivel "warn"

  Scenario: Unicidade case-insensitive bloqueia login duplicado e libera ao desconectar
    Given um servidor Wonder World em execucao
    When o cliente "sess1" faz login com usuario "dummy" e senha "dummy"
    Then o cliente "sess1" recebe login aprovado com usuario "dummy" e is_gm falso
    When o cliente "sess2" tenta login com usuario "DUMMY" e senha "dummy"
    Then o cliente "sess2" recebe erro de autenticacao motivo "already_logged_in"
    When o cliente "sess1" desconecta
    And o cliente "sess2" faz login com usuario "DUMMY" e senha "dummy"
    Then o cliente "sess2" recebe login aprovado com usuario "dummy" e is_gm falso

  Scenario: Persistencia SQLite WAL preserva progresso, stats e quests apos restart do servidor
    Given um servidor Wonder World em execucao
    And o cliente "heroi" entrou no mapa 300 como "WalHero" usando conta "dummy" classe 1
    When o cliente "heroi" muda para o mapa 301
    And o cliente "heroi" aceita e completa a quest 4 com o NPC 16
    And o cliente "heroi" move para a posicao X 1888 e Y 671
    And o servidor e reiniciado no mesmo banco SQLite WAL
    And o cliente "heroi2" reconecta no mapa com "WalHero" usando conta "dummy"
    Then o snapshot de "heroi2" tem mapa 301, nivel 2, exp 9, max_exp 15, zed 100 e X 1888
    And o personagem "heroi2" no mapa 301 possui 5 bonus_stats, 2 skill_points, item 4414 e quest 4 "completed"
