package repo

const BadQuery = "SELECT * FROM parts WHERE quantity > 0" // want "partsinvariant: forbidden 'quantity > 0'"
const GoodQuery = "SELECT * FROM parts WHERE quantity >= 0"
