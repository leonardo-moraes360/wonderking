@onda2 @social @party @friends @guild @pets
Feature: 06 - Social: Chat Estendido, Party, Party Forum, Amigos, Guilda e Pets

  Scenario: Chat estendido entrega Whisper cross-channel, sinaliza offline e respeita blocklist
    Given um servidor Wonder World em execucao
    And os clientes "alice" e "bob" estao online em mapas diferentes
    When "alice" envia chat.whisper para "bob" com texto "Oi Bob!"
    Then "bob" recebe a mensagem privada com remetente "alice"
    When "alice" envia chat.whisper para "JogadorOffline"
    Then "alice" recebe erro real informando que o destinatario esta offline
    When "bob" bloqueia "alice" via friend.block
    And "alice" envia chat.whisper para "bob"
    Then "bob" nao recebe a mensagem bloqueada

  Scenario: Party limita a 4 membros, rotaciona lider ao sair sem dissolver grupo e sincroniza HP/MP
    Given um servidor Wonder World em execucao
    And existem 5 clientes online no mesmo canal
    When o lider convida e forma uma party com 4 membros
    And tenta convidar o 5o jogador via party.invite
    Then o servidor rejeita porque a party atingiu o limite maximo de 4 membros
    When o lider sai da party via party.leave
    Then a party nao e dissolvida e a lideranca rotaciona para o proximo membro
    When um membro sofre dano
    Then os colegas de party recebem atualizacao sincronizada de HP e MP em party.state

  Scenario: Party aplica EXP split 1x por delta individual no mesmo mapa e respeita DropsMethod
    Given um servidor Wonder World em execucao
    And uma party de 2 jogadores esta no mapa 301 e um 3o colega esta no mapa 300
    When o lider mata um mob no mapa 301 com DropsMethod configurado como RoundRobin
    Then apenas os membros vivos no mapa 301 recebem EXP 1x calculado pelo delta individual
    And o colega no mapa 300 nao recebe EXP nem provoca erro
    And o TTRO do drop respeita a regra DropsMethod da party

  Scenario: Party Forum gera IDs monotonicos, bloqueia party lotada e expira ao desconectar
    Given um servidor Wonder World em execucao
    And um lider de party com 2 membros publica um anuncio via party.forum_post
    Then o anuncio recebe um ID monotonico positivo visivel em party.forum_list
    When a party atinge 4 membros ou o lider desconecta
    Then o anuncio e removido automaticamente do Party Forum

  Scenario: Amigos persistem relacao bidirecional ACID em SQL e sincronizam presenca online
    Given um servidor Wonder World em execucao
    And os clientes "alice" e "bob" estao online
    When "alice" envia friend.invite para "bob" e "bob" aceita via friend.respond
    Then a amizade bidirecional e persistida em character_friends
    When "bob" desconecta e reconecta
    Then "alice" recebe notificacoes friend.status de offline e online para "bob"
    When "alice" remove "bob" via friend.remove
    Then ambos os lados da amizade sao removidos atomicamente do banco

  Scenario: Guilda cross-channel consome item 1675, valida nome unico, RBAC por rank e disband limpo
    Given um servidor Wonder World em execucao
    And o cliente "fundador" possui o item 1675 (Guild Union Stone) e envia guild.create "Cavaleiros"
    Then o item 1675 e consumido, a guilda "Cavaleiros" e persistida e "fundador" recebe rank 5 (Master)
    When outro jogador tenta criar guilda com nome "CAVALEIROS"
    Then o servidor rejeita por unicidade case-insensitive
    When um membro rank 1 tenta expulsar outro membro ou dissolver a guilda
    Then o servidor rejeita por falta de permissao RBAC
    When "fundador" envia guild.disband
    Then a guilda e removida da memoria e do SQL e nenhum membro retorna a ela apos relogin

  Scenario: Pets nao-P2W replicam ActivePet, validam auto-loot e alimentam saciedade com item 3934
    Given um servidor Wonder World em execucao
    And o cliente "treinador" possui um pet valido de pets.json e o item 3934 (Pet Food)
    When o cliente "treinador" envia pet.summon
    Then o estado ActivePet e replicado aos jogadores no mapa via pet.state
    When o cliente "treinador" envia pet.loot para um drop dentro do alcance e TTRO permitido
    Then o pet coleta o item para o inventario de "treinador"
    When a saciedade do pet decai e "treinador" envia pet.feed com item 3934
    Then a saciedade aumenta em 20 ate o cap 100 sem aceitar item excluido 4479
