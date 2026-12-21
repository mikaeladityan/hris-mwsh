import prisma from '../config/prisma.js';
import { redisClient } from '../config/redis.js';
import { seedRbac } from '../../prisma/seed-data/rbac.js';
import { assertCurrentTestEnvironment } from './test-environment.js';

export const TEST_SUPERADMIN_ID = "aaaaaaaa-0000-0000-0000-000000000001";
export const TEST_STAFF_ID      = "aaaaaaaa-0000-0000-0000-000000000002";
export const TEST_DIVISION_SLUG = "test-unit";

export async function resetDatabase(): Promise<void> {
  await assertCurrentTestEnvironment();
  await prisma.notification.deleteMany();
  await prisma.loggingActivity.deleteMany();
  await prisma.refreshToken.deleteMany();
  await prisma.suspiciousActivity.deleteMany();
  await prisma.account.deleteMany();    // cascades → user → addresses
  await seedRbacFixtures();
}

async function seedRbacFixtures(): Promise<void> {
  await seedRbac(prisma);

  // Before #109 this setup stored `staff` as a system Position. Delegation reads
  // is_system from the DB, so the test staff Role must be a ranked non-system level.
  const staff = await prisma.position.findUniqueOrThrow({ where: { slug: 'staff' } });
  if (staff.is_system || staff.rank === null) {
    const max = await prisma.position.aggregate({ _max: { rank: true }, where: { is_system: false } });
    await prisma.position.update({
      where: { id: staff.id },
      data: { is_system: false, rank: (max._max.rank ?? 0) + 1 },
    });
  }

  const testUnit = await prisma.division.upsert({
    where:  { slug: TEST_DIVISION_SLUG },
    update: { parent_id: null, deleted_at: null },
    create: { name: 'Test Unit', slug: TEST_DIVISION_SLUG },
  });
  const superadminRole = await prisma.role.findUniqueOrThrow({ where: { slug: 'superadmin' } });
  const staffRole = await prisma.role.upsert({
    where:  { slug: 'staff' },
    update: { division_id: testUnit.id, position_id: staff.id, permissions: [] },
    create: { slug: 'staff', division_id: testUnit.id, position_id: staff.id, permissions: [] },
  });

  // Fixed test accounts for route tests — required by requireActive middleware.
  await prisma.account.create({
    data: {
      id:       TEST_SUPERADMIN_ID,
      email:    'superadmin@test.local',
      password: 'dummy-not-used-in-token-tests',
      status:   'ACTIVE',
      role_id:  superadminRole.id,
    },
  });

  await prisma.account.create({
    data: {
      id:       TEST_STAFF_ID,
      email:    'staff@test.local',
      password: 'dummy-not-used-in-token-tests',
      status:   'ACTIVE',
      role_id:  staffRole.id,
    },
  });
}

export async function flushRedis(): Promise<void> {
  await assertCurrentTestEnvironment();
  await redisClient.flushdb();
}
