@onda3 @maps @ratelimit
Feature: 10 - Mapas Reais Canonicos (shared/data/maps) e Rate-Limit de Login Argon2i

  @maps
  Scenario: Carregamento real de mapas canonicos alem de 300 e 301 le footholds, portais normais e spawns de shared/data/maps
    Given um servidor Wonder World em execucao
    Then o servidor carrega geometria real a partir de shared/data/maps para os mapas canonicos:
      | map_id | nome          | min_footholds | min_portais | min_spawns |
      | 303    | Vila de Elgale | 100           | 4           | 10         |
      | 316    | Ponte Dioraf  | 80            | 2           | 5          |
      | 890    | [Mina]         | 10            | 1           | 1          |
      | 994    | Open Market   | 30            | 1           | 2          |
      | 109    | North Lab 9F  | 40            | 2           | 1          |
    And nenhuma sala desses mapas utiliza geometria sintetizada vazia ou fallback hardcoded de tutorial

  @maps
  Scenario: Transicao por portal normal real funciona entre mapas carregados de shared/data/maps
    Given um servidor Wonder World em execucao
    And o cliente "viajante" entrou no mapa 303 (Elgaill Town) com personagem valido
    When "viajante" usa o portal normal real do mapa 303 para o mapa 994 (Open Market) via map.change
    Then "viajante" recebe map.changed para o mapa 994 com snapshot e footholds reais de Open Market
    When "viajante" usa o portal normal real de retorno do mapa 994 para o mapa 303 via map.change
    Then "viajante" retorna ao mapa 303 com sucesso e persistencia consistente

  @auth @ratelimit
  Scenario: Rate-limit de login Argon2i bloqueia brute-force apos exceder limite antes do hash
    Given um servidor Wonder World em execucao com rate-limit de login configurado
    When o cliente "atacante" envia tentativas consecutivas de login com senha incorreta para "dummy" alem do limite configurado
    Then o servidor bloqueia a tentativa excedente retornando erro de rate-limit antes de executar Argon2i
    And o tempo de resposta da tentativa bloqueada comprova rejeicao imediata sem custo de hash

  @auth @ratelimit
  Scenario: Rate-limit de login libera acesso apos janela de expiracao ou sucesso sem afetar outras contas
    Given um servidor Wonder World em execucao com rate-limit de login de janela curta
    When o cliente "atacante" excede o limite de falhas na conta "dummy" recebendo bloqueio de rate-limit
    Then o cliente "legitimo" consegue fazer login normalmente com a conta "wk3r" sem ser bloqueado
    When a janela de rate-limit expira
    And o cliente "atacante" faz login com usuario "dummy" e senha correta "dummy"
    Then o login de "atacante" e aprovado normalmente e o contador de falhas e resetado
