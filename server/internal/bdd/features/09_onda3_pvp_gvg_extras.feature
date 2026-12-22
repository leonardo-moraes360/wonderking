@onda3 @pvp @gvg @extras
Feature: 09 - Onda 3: PvP Rooms WebSocket, GvG, MonsterBook, WonderPuzzle, WonderGate e MemoryStone

  @pvp
  Scenario: PvP Room sobre WebSocket valida senha, lotacao e controle de ready por jogador sem UDP 11050
    Given um servidor Wonder World em execucao
    And os clientes "host" e "desafiante" estao online no lobby PvP
    When "host" cria uma sala PvP protegida por senha "segredo" via pvp.create
    Then a sala e registrada no canal via WebSocket com status "waiting" sem uso de UDP 11050
    When "desafiante" tenta entrar na sala via pvp.join com senha incorreta "errada"
    Then o servidor rejeita a entrada por senha invalida
    When "desafiante" envia pvp.join com senha "segredo"
    Then "desafiante" ingressa na sala PvP e ambos os clientes recebem pvp.state atualizado
    When "host" envia pvp.ready verdadeiro repetidamente sozinho
    Then a partida nao inicia antes de "desafiante" tambem confirmar pvp.ready verdadeiro

  @pvp
  Scenario: PvP Room executa combate autoritativo em arena instanciada e persiste pvp_rankings e PvPLevel
    Given um servidor Wonder World em execucao
    And os clientes "lutadorA" e "lutadorB" estao prontos na mesma sala PvP
    When "lutadorA" inicia a partida via pvp.start
    Then ambos entram em uma arena PvP instanciada com placar zerado em pvp.state
    When "lutadorA" acerta golpes autoritativos em "lutadorB" via pvp.hit ate encerrar a partida
    Then o servidor declara "lutadorA" vencedor em pvp.state e encerra a arena instanciada
    And o ranking em pvp_rankings e a patente PvPLevel de "lutadorA" e "lutadorB" sao persistidos e retornados em pvp.rank

  @pvp
  Scenario: PvP Room executa cleanup automatico quando um jogador desconecta
    Given um servidor Wonder World em execucao
    And os clientes "lutadorA" e "lutadorB" estao em partida PvP ativa
    When "lutadorB" desconecta abruptamente durante a partida
    Then o servidor encerra a partida PvP, limpa a sala e libera "lutadorA" sem estado orfao

  @gvg
  Scenario: GvG autoritativo entre duas guildas via WebSocket registra placar e persiste em gvg_records
    Given um servidor Wonder World em execucao
    And existem duas guildas "OrdemSolar" e "LegiaoLunar" com seus lideres online
    When o lider de "OrdemSolar" envia gvg.challenge para "LegiaoLunar"
    And o lider de "LegiaoLunar" aceita via gvg.respond
    Then a partida GvG inicia autoritativamente via WebSocket com status ativo em gvg.state
    When "OrdemSolar" pontua sobre "LegiaoLunar" ate a conclusao da partida GvG
    Then o servidor declara "OrdemSolar" vencedora em gvg.state e persiste o historico em gvg_records

  @monsterbook
  Scenario: MonsterBook e Transform funcionam de forma data-driven alem do Yellow Puma 21
    Given um servidor Wonder World em execucao
    And o cliente "colecionador" esta online no mundo
    When "colecionador" tenta transformar em um mob nao desbloqueado via monsterbook.transform
    Then o servidor rejeita a transformacao por mob nao desbloqueado no MonsterBook
    When "colecionador" desbloqueia um mob do catalogo diferente do Yellow Puma 21 ao abate-lo ou registra-lo
    And consulta monsterbook.list
    Then o mob aparece na lista de desbloqueados de "colecionador"
    When "colecionador" envia monsterbook.transform para o mob desbloqueado
    Then o servidor aplica a transformacao em monsterbook.state validando o catalogo real
    When "colecionador" envia monsterbook.transform com mob_id 0
    Then a transformacao e revertida ao estado normal em monsterbook.state

  @wonderpuzzle
  Scenario: WonderPuzzle valida respostas estritamente no servidor e premia apenas uma vez
    Given um servidor Wonder World em execucao
    And o cliente "jogador" esta online para resolver um WonderPuzzle
    When "jogador" envia wonderpuzzle.submit com indices de resposta invalidos
    Then o servidor rejeita a resposta em wonderpuzzle.state sem conceder recompensa
    When "jogador" envia wonderpuzzle.submit com a solucao valida do puzzle
    Then o servidor marca o puzzle como resolvido e entrega a recompensa canonica uma unica vez
    When "jogador" reenvia wonderpuzzle.submit para o mesmo puzzle ja resolvido
    Then o servidor rejeita o resgate duplicado impedindo farm infinito

  @wondergate
  Scenario: WonderGate valida gate ativo no canal antes de transportar para o mapa bonus
    Given um servidor Wonder World em execucao
    And o cliente "explorador" esta online no mapa 303 sem nenhum WonderGate ativo
    When "explorador" envia wondergate.enter para um gate inativo
    Then o servidor rejeita a entrada em wondergate.state e "explorador" permanece no mapa 303
    When um WonderGate e ativado no canal para o mapa 303
    And "explorador" envia wondergate.enter para o gate ativo
    Then o servidor transporta "explorador" para o mapa bonus configurado em wondergate.state

  @memorystone
  Scenario: MemoryStone respeita whitelist IsMemoryStoneAllowedMap permitindo 303 e bloqueando mapas proibidos
    Given um servidor Wonder World em execucao
    And o cliente "viajante" possui o item classico 4125 (Teleport Stone [M]) no mapa 303
    When "viajante" envia memorystone.bind no slot 0 estando no mapa 303 (Elgaill Town)
    Then o servidor persiste o ponto salvo no slot 0 e retorna ok em memorystone.state
    When "viajante" muda para o mapa 316 e envia memorystone.use para o slot 0
    Then o servidor consome o uso autorizado e transporta "viajante" de volta ao mapa 303
    When "viajante" tenta memorystone.bind em mapas fora da whitelist (Mission Map 10, Item Mall 999 e arena PvP 989)
    Then o servidor rejeita o bind em todos os mapas proibidos pela whitelist IsMemoryStoneAllowedMap
