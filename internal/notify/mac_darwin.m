#import <Foundation/Foundation.h>
#import <UserNotifications/UserNotifications.h>
#include "_cgo_export.h"

static NSString *const permissionCategory = @"permission";

static NSString *text(const char *value) {
	NSString *string = value ? [NSString stringWithUTF8String:value] : nil;
	return string ?: @"";
}

@interface DucorinNotificationDelegate : NSObject <UNUserNotificationCenterDelegate>
@end

@implementation DucorinNotificationDelegate

// Ducorin is a menu bar app, so it often counts as frontmost; show the banner anyway.
- (void)userNotificationCenter:(UNUserNotificationCenter *)center
       willPresentNotification:(UNNotification *)notification
         withCompletionHandler:(void (^)(UNNotificationPresentationOptions))completionHandler {
	completionHandler(UNNotificationPresentationOptionBanner | UNNotificationPresentationOptionList | UNNotificationPresentationOptionSound);
}

- (void)userNotificationCenter:(UNUserNotificationCenter *)center
    didReceiveNotificationResponse:(UNNotificationResponse *)response
             withCompletionHandler:(void (^)(void))completionHandler {
	NSDictionary *info = response.notification.request.content.userInfo;
	NSString *action = response.actionIdentifier;
	if ([action isEqualToString:UNNotificationDefaultActionIdentifier]) {
		action = @"open";
	}
	NSString *permissionID = [info[@"permissionID"] isKindOfClass:[NSString class]] ? info[@"permissionID"] : @"";
	NSString *path = [info[@"path"] isKindOfClass:[NSString class]] ? info[@"path"] : @"";
	ducorinMacNotificationAction((char *)action.UTF8String, (char *)permissionID.UTF8String, (char *)path.UTF8String);
	completionHandler();
}

@end

static DucorinNotificationDelegate *delegate;

bool ducorinMacNotificationsAvailable(void) {
	return NSBundle.mainBundle.bundleIdentifier != nil;
}

void ducorinMacNotificationsStart(void) {
	UNUserNotificationCenter *center = UNUserNotificationCenter.currentNotificationCenter;
	delegate = [DucorinNotificationDelegate new];
	center.delegate = delegate;

	UNNotificationAction *allow = [UNNotificationAction actionWithIdentifier:@"allow" title:@"Allow" options:UNNotificationActionOptionNone];
	UNNotificationAction *deny = [UNNotificationAction actionWithIdentifier:@"deny" title:@"Deny" options:UNNotificationActionOptionDestructive];
	UNNotificationCategory *permission = [UNNotificationCategory categoryWithIdentifier:permissionCategory
	                                                                            actions:@[ allow, deny ]
	                                                                  intentIdentifiers:@[]
	                                                                            options:UNNotificationCategoryOptionNone];
	[center setNotificationCategories:[NSSet setWithObject:permission]];

	[center requestAuthorizationWithOptions:(UNAuthorizationOptionAlert | UNAuthorizationOptionSound)
	                      completionHandler:^(BOOL granted, NSError *error) {
		                      if (error != nil) {
			                      ducorinMacNotificationError((char *)error.localizedDescription.UTF8String);
		                      } else if (!granted) {
			                      ducorinMacNotificationError((char *)"notifications are turned off for Ducorin in System Settings");
		                      }
	                      }];
}

void ducorinMacNotify(const char *identifier, const char *title, const char *body, const char *permissionID, const char *path) {
	UNMutableNotificationContent *content = [UNMutableNotificationContent new];
	content.title = text(title);
	content.body = text(body);
	content.sound = UNNotificationSound.defaultSound;
	content.threadIdentifier = text(identifier);
	content.userInfo = @{@"permissionID" : text(permissionID), @"path" : text(path)};
	if (permissionID != NULL && permissionID[0] != '\0') {
		content.categoryIdentifier = permissionCategory;
	}
	UNNotificationRequest *request = [UNNotificationRequest requestWithIdentifier:text(identifier) content:content trigger:nil];
	[UNUserNotificationCenter.currentNotificationCenter addNotificationRequest:request
	                                                     withCompletionHandler:^(NSError *error) {
		                                                     if (error != nil) {
			                                                     ducorinMacNotificationError((char *)error.localizedDescription.UTF8String);
		                                                     }
	                                                     }];
}
