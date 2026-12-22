@onda2 @economy @trade @warehouse @enchant @craft @mining
Feature: 05 - Economia P2P (Trade), Warehouse ACID, Enchant, Craft, Cook e Mineracao

  Scenario: PlayerTrade segue FSM Requested -> Open -> Locked -> Commit com escrow anti-dupe ACID
    Given um servidor Wonder World em execucao
    And os clientes "alice" e "bob" estao no mesmo mapa 300 com itens e Zed validos
    When "alice" envia trade.request para "bob" e "bob" aceita com trade.respond
    Then a sessao de troca entra no estado "open"
    When "alice" oferece um item por UID e "bob" oferece 500 Zed via trade.offer
    Then o item de "alice" fica bloqueado em escrow contra drop, venda ou oferta duplicada
    When "alice" e "bob" enviam trade.lock e depois trade.confirm
    Then o servidor executa CommitTrade em transacao SQL ACID unica transferindo item e 500 Zed

  Scenario: Alteracao de oferta destrava PlayerTrade e disconnect cancela devolvendo escrow
    Given um servidor Wonder World em execucao
    And os clientes "alice" e "bob" estao em trade "open" com ofertas registradas
    When "alice" envia trade.lock e "bob" altera sua oferta via trade.offer
    Then o estado da troca retorna para "open" destravando ambos os jogadores
    When "bob" desconecta abruptamente durante a troca
    Then a troca e cancelada automaticamente e o escrow de "alice" e liberado integralmente

  Scenario: Warehouse ACID compartilha itens e Zed por AccountID entre personagens da mesma conta
    Given um servidor Wonder World em execucao
    And a conta "dummy" possui dois personagens "CharUm" e "CharDois"
    When "CharUm" deposita um item e 300 Zed no Warehouse via warehouse.deposit
    Then o item e os 300 Zed sao debitados de "CharUm" e persistidos em account_warehouse
    When "CharDois" consulta warehouse.list e saca o item e 300 Zed via warehouse.withdraw
    Then "CharDois" recebe o item e 300 Zed e o saldo no Warehouse zera atomicamente

  Scenario: Enchant +0..+10 impede underflow, aplica 20% quebra apenas em +5..+9 e bloqueia item equipado
    Given um servidor Wonder World em execucao
    And o cliente "ferreiro" possui uma arma +0 em Equip e uma arma equipada em Equipped
    When o cliente "ferreiro" envia item.enchant para a arma equipada
    Then o servidor rejeita o enchant em item equipado
    When o cliente "ferreiro" envia item.enchant sem pedra valida (tipo 50/51)
    Then o servidor rejeita o enchant sem alterar o item
    When o cliente "ferreiro" enchanta uma arma +0 com pedra valida em caso de falha
    Then o nivel de enchant nunca sofre underflow abaixo de 0 (zero wrap para 254/255)
    And a tabela de probabilidades aplica 0% de quebra em +0..+4 e 20% de quebra em +5..+9

  Scenario: Craft e Cook validam receita, somam materiais em multiplos stacks e debitam Zed atomicamente
    Given um servidor Wonder World em execucao
    And o cliente "artesao" aprendeu uma receita de Craft com 10000 Zed e materiais divididos em 2 stacks
    When o cliente "artesao" envia craft.make para a receita aprendida
    Then o servidor consome os materiais entre stacks, debita 10000 Zed e entrega o item resultante com raridade
    When o cliente "artesao" tenta craft.make sem materiais suficientes
    Then o servidor rejeita atomicamente sem debitar Zed nem consumir materiais parciais

  Scenario: Mineracao exige mapa 890 Mining Site e picareta classica 436
    Given um servidor Wonder World em execucao
    And o cliente "mineiro" esta no mapa 300 fora de Mining Site
    When o cliente "mineiro" envia mining.gather
    Then o servidor rejeita mineracao fora do mapa 890
    When o cliente "mineiro" entra no mapa 890 sem picareta classica 436
    And envia mining.gather
    Then o servidor rejeita por ausencia da picareta classica 436
    When o cliente "mineiro" possui a picareta 436 no mapa 890 e envia mining.gather
    Then o servidor sorteia minerios da tabela canonica sem incluir itens P2W excluidos
