import {
  SiPostgresql,
  SiMysql,
  SiMariadb,
  SiSqlite,
  SiClickhouse,
  SiSnowflake,
  SiApachecassandra,
  SiRedis,
  SiElasticsearch,
  SiMongodb,
  SiNeo4J,
  SiInfluxdb,
} from 'react-icons/si'
import { TbDatabase } from 'react-icons/tb'

// Brand logos where react-icons/si has one; a generic database glyph for
// engines without an official simple-icons mark (Oracle, SQL Server,
// Firebird, QuestDB).
const ENGINE_ICON = {
  postgresql: SiPostgresql,
  mysql: SiMysql,
  mariadb: SiMariadb,
  sqlite: SiSqlite,
  clickhouse: SiClickhouse,
  snowflake: SiSnowflake,
  cassandra: SiApachecassandra,
  redis: SiRedis,
  elasticsearch: SiElasticsearch,
  mongodb: SiMongodb,
  neo4j: SiNeo4J,
  influxdb2: SiInfluxdb,
  influxdb3: SiInfluxdb,
}

export default function EngineIcon({ type, size = 14, className }) {
  const Comp = ENGINE_ICON[type] || TbDatabase
  return <Comp size={size} className={className} />
}
